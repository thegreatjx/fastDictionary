//go:build !android

package ocr

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	ort "github.com/getcharzp/onnxruntime_purego"
)

const (
	ModelDirEnv   = "FASTDICTIONARY_INDRA_DIR"
	RuntimeEnv    = "FASTDICTIONARY_ORT_DLL"
	DevDirEnv     = "FASTDICTIONARY_INDRA_DEV"
	MaxLines      = 64
	MinLineScore  = 0.35
	MinLineHeight = 8
	MinLineWidth  = 12
	RetryCooldown = 30 * time.Second
)

type IndraOptions struct {
	IsShippedBuild func() bool
	IsElevated     func() bool
	RecoverLog     func(string)
}

func (o IndraOptions) allowEnvOverride() bool {
	shipped := o.IsShippedBuild != nil && o.IsShippedBuild()
	elevated := o.IsElevated != nil && o.IsElevated()
	return !shipped && !elevated
}

func (o IndraOptions) isShipped() bool {
	return o.IsShippedBuild != nil && o.IsShippedBuild()
}

type IndraEngine struct {
	mu       sync.RWMutex
	closed   bool
	eng      *ort.Engine
	opts     *ort.SessionOptions
	det      *ort.Session
	recCJK   *ort.Session
	recLatin *ort.Session
	script   *ort.Session
	window   int

	vocabCJK   []string
	vocabLatin []string

	closeOnce sync.Once
}

type indraVocab struct {
	Blank int      `json:"blank"`
	Chars []string `json:"chars"`
}

type indraMeta struct {
	Vocab     json.RawMessage `json:"vocab"`
	VocabCJK  json.RawMessage `json:"vocab_cjk"`
	RecWindow int             `json:"rec_window"`
}

func LookupDirs(opts IndraOptions) []string {
	var out []string
	if opts.allowEnvOverride() {
		if d := strings.TrimSpace(os.Getenv(ModelDirEnv)); d != "" {
			out = append(out, d)
		}
	}
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		out = append(out, filepath.Join(base, "indra-models"),
			filepath.Join(base, "models", "indra"))
	}
	return out
}

func DevDirs() []string {
	return []string{filepath.Join("build", "indra-models"), "indra-models"}
}

func runtimeLibName(goos string) string {
	switch goos {
	case "windows":
		return "onnxruntime.dll"
	case "darwin":
		return "libonnxruntime.dylib"
	default:
		return "libonnxruntime.so"
	}
}

func RuntimeCandidates(opts IndraOptions) []string {
	return runtimeCandidatesForOS(runtime.GOOS, opts)
}

func runtimeCandidatesForOS(goos string, opts IndraOptions) []string {
	var out []string
	if opts.allowEnvOverride() {
		if d := strings.TrimSpace(os.Getenv(RuntimeEnv)); d != "" {
			out = append(out, d)
		}
	}
	lib := runtimeLibName(goos)
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		out = append(out, filepath.Join(base, lib))
		if goos == "darwin" {
			out = append(out, filepath.Join(base, "..", "Frameworks", lib))
		}
	}
	switch goos {
	case "windows":
		if root := os.Getenv("SystemRoot"); root != "" {
			out = append(out, filepath.Join(root, "System32", lib))
		}
	case "darwin":
		out = append(out,
			filepath.Join("/opt/homebrew/lib", lib),
			filepath.Join("/usr/local/lib", lib),
		)
	default:
		out = append(out,
			filepath.Join("/usr/local/lib", lib),
			filepath.Join("/usr/lib", lib),
		)
	}
	return out
}

func IntraOpThreads() int32 {
	n := runtime.NumCPU()
	if n < 1 {
		return 1
	}
	if n > 4 {
		return 4
	}
	return int32(n)
}

func LoadIndra(opts IndraOptions) (*IndraEngine, error) {
	modelDir := ""
	candidates := LookupDirs(opts)
	if !opts.isShipped() && !strings.EqualFold(os.Getenv(DevDirEnv), "0") {
		candidates = append(candidates, DevDirs()...)
	}
	for _, d := range candidates {
		if _, err := os.Stat(filepath.Join(d, "det.onnx")); err == nil {
			modelDir = d
			break
		}
	}
	if modelDir == "" {
		return nil, fmt.Errorf("找不到模型文件（det.onnx），见 %s", ModelDirEnv)
	}

	runtimePath := ""
	for _, p := range RuntimeCandidates(opts) {
		if _, err := os.Stat(p); err == nil {
			runtimePath = p
			break
		}
	}
	if runtimePath == "" {
		return nil, fmt.Errorf("找不到 %s，见 %s", runtimeLibName(runtime.GOOS), RuntimeEnv)
	}

	eng, err := ort.NewEngine(runtimePath)
	if err != nil {
		return nil, fmt.Errorf("加载 onnxruntime 失败：%w", err)
	}
	sessOpts, err := eng.NewSessionOptions()
	if err != nil {
		eng.Destroy()
		return nil, err
	}
	_ = sessOpts.SetIntraOpNumThreads(IntraOpThreads())

	e := &IndraEngine{eng: eng, opts: sessOpts}
	open := func(name string) (*ort.Session, error) {
		t := time.Now()
		s, err := eng.NewSession(filepath.Join(modelDir, name), sessOpts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		log.Printf("fastDictionary: indra %s ready in %v", name, time.Since(t).Round(time.Millisecond))
		return s, nil
	}

	if e.det, err = open("det.onnx"); err != nil {
		e.Destroy()
		return nil, err
	}
	if e.recCJK, err = open("rec_cjk.onnx"); err != nil {
		e.Destroy()
		return nil, err
	}
	if s, err := open("rec.onnx"); err == nil {
		e.recLatin = s
	} else {
		log.Printf("fastDictionary: indra optional rec.onnx skipped: %v", err)
	}
	if s, err := open("script.onnx"); err == nil {
		e.script = s
	} else {
		log.Printf("fastDictionary: indra optional script.onnx skipped: %v", err)
	}

	if err := e.loadVocab(modelDir); err != nil {
		e.Destroy()
		return nil, err
	}
	return e, nil
}

func (e *IndraEngine) loadVocab(modelDir string) error {
	raw, err := os.ReadFile(filepath.Join(modelDir, "meta.json"))
	if err != nil {
		return fmt.Errorf("读取 meta.json 失败：%w", err)
	}
	var m indraMeta
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("解析 meta.json 失败：%w", err)
	}
	parse := func(field json.RawMessage) ([]string, error) {
		if len(field) == 0 {
			return nil, nil
		}
		var asString string
		if err := json.Unmarshal(field, &asString); err == nil {
			var v indraVocab
			if err := json.Unmarshal([]byte(asString), &v); err != nil {
				return nil, err
			}
			return v.Chars, nil
		}
		var v indraVocab
		if err := json.Unmarshal(field, &v); err != nil {
			return nil, err
		}
		return v.Chars, nil
	}
	if e.vocabCJK, err = parse(m.VocabCJK); err != nil {
		return fmt.Errorf("解析中文词表失败：%w", err)
	}
	if e.vocabLatin, err = parse(m.Vocab); err != nil {
		e.vocabLatin = nil
	}
	if len(e.vocabCJK) == 0 {
		return fmt.Errorf("中文词表为空")
	}
	e.window = m.RecWindow
	if e.window < 1 {
		e.window = 1
	}
	return nil
}

func (e *IndraEngine) Acquire() bool {
	if e == nil {
		return false
	}
	e.mu.RLock()
	if e.closed {
		e.mu.RUnlock()
		return false
	}
	return true
}

func (e *IndraEngine) Release() {
	e.mu.RUnlock()
}

func (e *IndraEngine) Destroy() {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.closed = true
	e.closeOnce.Do(func() {
		for _, s := range []*ort.Session{e.det, e.recCJK, e.recLatin, e.script} {
			if s != nil {
				s.Destroy()
			}
		}
		if e.opts != nil {
			e.opts.Destroy()
		}
		if e.eng != nil {
			e.eng.Destroy()
		}
	})
	e.mu.Unlock()
}

func DestroyOrtOutputs(out map[string]*ort.Value) {
	for _, v := range out {
		if v != nil {
			v.Destroy()
		}
	}
}

func (e *IndraEngine) Status() string {
	if !e.Acquire() {
		return "未启用：引擎正在关闭"
	}
	defer e.Release()
	parts := []string{"已就绪"}
	if e.recLatin == nil || e.script == nil || len(e.vocabLatin) == 0 {
		parts = append(parts, "（仅中文识别器）")
	}
	return strings.Join(parts, "")
}

func (e *IndraEngine) Recognize(ctx context.Context, img image.Image) (string, error) {
	if !e.Acquire() {
		return "", context.Canceled
	}
	defer e.Release()
	if err := ctx.Err(); err != nil {
		return "", err
	}

	page := ToGray(img)
	if page.W < 2 || page.H < 2 {
		return "", fmt.Errorf("图片太小")
	}

	boxes, err := e.Detect(ctx, page)
	if err != nil {
		return "", err
	}
	if len(boxes) == 0 {
		return "", nil
	}
	SortBoxesByY(boxes)
	if len(boxes) > MaxLines {
		log.Printf("fastDictionary: indra truncated %d detected lines to %d", len(boxes), MaxLines)
		boxes = boxes[:MaxLines]
	}

	var lines []string
	for _, b := range boxes {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		txt, err := e.readLine(page, b)
		if err != nil {
			log.Printf("fastDictionary: indra readLine skipped: %v", err)
			continue
		}
		if strings.TrimSpace(txt) == "" {
			continue
		}
		lines = append(lines, txt)
	}
	return strings.Join(lines, "\n"), nil
}

func (e *IndraEngine) Detect(ctx context.Context, page GrayImage) ([]LineBox, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ink, ph, pw, scale := DetPageToInput(page)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	in, err := ort.NewTensor([]int64{1, 1, int64(ph), int64(pw)}, ink)
	if err != nil {
		return nil, err
	}
	defer in.Destroy()

	out, err := e.det.Run(map[string]*ort.Value{"x": in})
	if err != nil {
		return nil, fmt.Errorf("检测失败：%w", err)
	}
	defer DestroyOrtOutputs(out)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v, ok := out["out"]
	if !ok {
		return nil, fmt.Errorf("检测输出缺失")
	}
	shape, err := v.GetShape()
	if err != nil || len(shape) != 4 {
		return nil, fmt.Errorf("检测输出形状异常")
	}
	h, w := int(shape[2]), int(shape[3])
	data, err := ort.GetTensorData[float32](v)
	if err != nil {
		return nil, err
	}
	boxes := DetDecode(data, h, w, scale)
	kept := boxes[:0]
	for _, b := range boxes {
		if b.Score < MinLineScore {
			continue
		}
		if b.Y1-b.Y0 < MinLineHeight || b.X1-b.X0 < MinLineWidth {
			continue
		}
		kept = append(kept, b)
	}
	return DropNestedBoxes(kept), nil
}

func (e *IndraEngine) readLine(page GrayImage, box LineBox) (string, error) {
	sess := e.recCJK
	window, vocab := 1, e.vocabCJK

	if e.script != nil && e.recLatin != nil && len(e.vocabLatin) > 0 {
		if !PreferCJKRecognizer(e.classifyScript(page, box), box.Y1-box.Y0) {
			sess, vocab, window = e.recLatin, e.vocabLatin, maxInt(1, e.window)
			if LineHeight*window != LatinHeight && LatinHeight%LineHeight == 0 {
				window = LatinHeight / LineHeight
			}
		}
	}

	ink, width, height := CropLine(page, box, LineHeight, window)
	return e.runRecognizer(sess, vocab, ink, width, height)
}

func (e *IndraEngine) classifyScript(page GrayImage, box LineBox) ScriptKind {
	ink, width, height := CropLine(page, box, LineHeight, 1)
	in, err := ort.NewTensor([]int64{1, 1, int64(height), int64(width)}, ink)
	if err != nil {
		return ScriptCJK
	}
	defer in.Destroy()
	widths, err := ort.NewTensor([]int64{1}, []int64{int64(width)})
	if err != nil {
		return ScriptCJK
	}
	defer widths.Destroy()

	out, err := e.script.Run(map[string]*ort.Value{"x": in, "widths": widths})
	if err != nil {
		return ScriptCJK
	}
	defer DestroyOrtOutputs(out)
	p, ok := out["p"]
	if !ok {
		return ScriptCJK
	}
	probs, err := ort.GetTensorData[float32](p)
	if err != nil || len(probs) < 4 {
		return ScriptCJK
	}
	best, bestP := ScriptCJK, float32(0)
	for i := 0; i < 4; i++ {
		if probs[i] > bestP {
			best, bestP = ScriptKind(i), probs[i]
		}
	}
	return best
}

func DecodeLength(idCount int, lens []int64) int {
	if len(lens) > 0 {
		if n := int(lens[0]); n >= 0 && n <= idCount {
			return n
		}
	}
	return idCount
}

func (e *IndraEngine) runRecognizer(s *ort.Session, vocab []string, ink []float32, width, height int) (string, error) {
	in, err := ort.NewTensor([]int64{1, 1, int64(height), int64(width)}, ink)
	if err != nil {
		return "", err
	}
	defer in.Destroy()
	widths, err := ort.NewTensor([]int64{1}, []int64{int64(width)})
	if err != nil {
		return "", err
	}
	defer widths.Destroy()

	out, err := s.Run(map[string]*ort.Value{"x": in, "widths": widths})
	if err != nil {
		return "", fmt.Errorf("识别失败：%w", err)
	}
	defer DestroyOrtOutputs(out)
	ids, ok := out["ids"]
	if !ok {
		return "", fmt.Errorf("识别输出缺失")
	}
	idList, err := ort.GetTensorData[int64](ids)
	if err != nil {
		return "", err
	}
	length := len(idList)
	if lens, ok := out["lengths"]; ok {
		if ln, err := ort.GetTensorData[int64](lens); err == nil {
			length = DecodeLength(len(idList), ln)
		}
	}

	return DecodeIDs(idList[:length], vocab), nil
}

func DecodeIDs(ids []int64, vocab []string) string {
	var b strings.Builder
	for _, raw := range ids {
		id := int(raw)
		idx := id - 1
		if id <= 0 || idx >= len(vocab) {
			continue
		}
		b.WriteString(vocab[idx])
	}
	return b.String()
}

type IndraManager struct {
	Opts    IndraOptions
	IdleTTL time.Duration
	Loader  func() (*IndraEngine, error)

	mu        sync.Mutex
	loadMu    sync.Mutex
	gen       uint64
	idleSeq   uint64
	inst      *IndraEngine
	err       error
	loaded    bool
	failedAt  time.Time
	idleTimer *time.Timer
}

func NewIndraManager(opts IndraOptions) *IndraManager {
	m := &IndraManager{
		Opts:    opts,
		IdleTTL: 5 * time.Minute,
	}
	m.Loader = func() (*IndraEngine, error) {
		return LoadIndra(m.Opts)
	}
	return m
}

func (m *IndraManager) touchIdleLocked(gen uint64) {
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
	m.idleSeq++
	seq := m.idleSeq
	if m.IdleTTL <= 0 || m.inst == nil {
		return
	}
	m.idleTimer = time.AfterFunc(m.IdleTTL, func() {
		if m.Opts.RecoverLog != nil {
			defer m.Opts.RecoverLog("internal/ocr/indra.go:idleUnload")
		}
		m.unloadIfIdle(gen, seq)
	})
}

func (m *IndraManager) unloadIfIdle(gen, seq uint64) {
	m.loadMu.Lock()
	defer m.loadMu.Unlock()

	m.mu.Lock()
	if m.gen != gen || m.idleSeq != seq || m.inst == nil {
		m.mu.Unlock()
		return
	}
	m.gen++
	inst := m.inst
	m.inst = nil
	m.loaded = false
	m.err = nil
	m.failedAt = time.Time{}
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
	m.mu.Unlock()
	if inst != nil {
		inst.Destroy()
		log.Printf("fastDictionary: Indra OCR unloaded after idle timeout")
	}
}

func (m *IndraManager) Get() (*IndraEngine, error) {
	m.mu.Lock()
	if m.loaded && m.err == nil {
		inst := m.inst
		m.touchIdleLocked(m.gen)
		m.mu.Unlock()
		return inst, nil
	}
	if m.loaded && m.err != nil && time.Since(m.failedAt) < RetryCooldown {
		inst, err := m.inst, m.err
		m.mu.Unlock()
		return inst, err
	}
	m.mu.Unlock()

	m.loadMu.Lock()
	defer m.loadMu.Unlock()

	m.mu.Lock()
	if m.loaded && m.err == nil {
		inst := m.inst
		m.touchIdleLocked(m.gen)
		m.mu.Unlock()
		return inst, nil
	}
	if m.loaded && m.err != nil && time.Since(m.failedAt) < RetryCooldown {
		inst, err := m.inst, m.err
		m.mu.Unlock()
		return inst, err
	}
	gen := m.gen
	loader := m.Loader
	m.mu.Unlock()

	inst, err := loader()

	m.mu.Lock()
	if m.gen != gen {
		m.mu.Unlock()
		if inst != nil {
			inst.Destroy()
		}
		return nil, context.Canceled
	}
	m.inst, m.err = inst, err
	m.loaded = true
	if err != nil {
		m.failedAt = time.Now()
		m.mu.Unlock()
		return inst, err
	}
	m.failedAt = time.Time{}
	m.touchIdleLocked(gen)
	m.mu.Unlock()
	return inst, nil
}

func (m *IndraManager) Close() {
	m.loadMu.Lock()
	defer m.loadMu.Unlock()

	m.mu.Lock()
	m.gen++
	inst := m.inst
	m.inst = nil
	m.loaded = false
	m.err = nil
	m.failedAt = time.Time{}
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
	m.mu.Unlock()
	if inst != nil {
		inst.Destroy()
	}
}
