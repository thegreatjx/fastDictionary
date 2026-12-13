//go:build windows

package main

import (
	"context"
	"fastDictionary/internal/ocr"
	"image"
	"log"
	"sync"
	"time"

	ort "github.com/getcharzp/onnxruntime_purego"
)

const (
	indraModelDirEnv    = ocr.ModelDirEnv
	indraRuntimeEnv     = ocr.RuntimeEnv
	indraDevDirEnv      = ocr.DevDirEnv
	indraMaxLines       = ocr.MaxLines
	indraMinLineScore   = ocr.MinLineScore
	indraMinLineHeight  = ocr.MinLineHeight
	indraMinLineWidth   = ocr.MinLineWidth
	indraRetryCooldown  = ocr.RetryCooldown
	indraLineHeight     = ocr.LineHeight
	indraLatinHeight    = ocr.LatinHeight
	indraLatinMinHeight = ocr.LatinMinHeight
)

type scriptKind = ocr.ScriptKind

const (
	scriptBase  = ocr.ScriptBase
	scriptCJK   = ocr.ScriptCJK
	scriptRTL   = ocr.ScriptRTL
	scriptWorld = ocr.ScriptWorld
)

type grayImage = ocr.GrayImage
type lineBox = ocr.LineBox

type indraEngine struct {
	inner    *ocr.IndraEngine
	fallback ocr.IndraEngine
}

func (e *indraEngine) impl() *ocr.IndraEngine {
	if e.inner != nil {
		return e.inner
	}
	return &e.fallback
}

func (e *indraEngine) acquire() bool {
	if e == nil {
		return false
	}
	return e.impl().Acquire()
}

func (e *indraEngine) release() {
	e.impl().Release()
}

func (e *indraEngine) Destroy() {
	if e == nil {
		return
	}
	e.impl().Destroy()
}

func (e *indraEngine) detect(ctx context.Context, page grayImage) ([]lineBox, error) {
	return e.impl().Detect(ctx, page)
}

var (
	indraMu        sync.Mutex
	indraLoadMu    sync.Mutex
	indraGen       uint64
	indraIdleSeq   uint64
	indraInst      *indraEngine
	indraErr       error
	indraLoaded    bool
	indraFailedAt  time.Time
	indraIdleTimer *time.Timer
	indraIdleTTL   = 5 * time.Minute

	indraLoadEngine = indraLoad
)

func indraHostOptions() ocr.IndraOptions {
	return ocr.IndraOptions{
		IsShippedBuild: isShippedBuild,
		IsElevated:     currentProcessElevated,
		RecoverLog:     recoverLog,
	}
}

func indraTouchIdleLocked(gen uint64) {
	if indraIdleTimer != nil {
		indraIdleTimer.Stop()
		indraIdleTimer = nil
	}
	indraIdleSeq++
	seq := indraIdleSeq
	ttl := indraIdleTTL
	if ttl <= 0 || indraInst == nil {
		return
	}
	indraIdleTimer = time.AfterFunc(ttl, func() {
		defer recoverLog("indra_ocr.go:idleUnload")
		indraUnloadIfIdle(gen, seq)
	})
}

func indraUnloadIfIdle(gen, seq uint64) {
	indraLoadMu.Lock()
	defer indraLoadMu.Unlock()

	indraMu.Lock()
	if indraGen != gen || indraIdleSeq != seq || indraInst == nil {
		indraMu.Unlock()
		return
	}
	indraGen++
	inst := indraInst
	indraInst = nil
	indraLoaded = false
	indraErr = nil
	indraFailedAt = time.Time{}
	if indraIdleTimer != nil {
		indraIdleTimer.Stop()
		indraIdleTimer = nil
	}
	indraMu.Unlock()
	if inst != nil {
		inst.Destroy()
		log.Printf("fastDictionary: Indra OCR unloaded after idle timeout")
	}
}

func indraLookupDirs() []string {
	return ocr.LookupDirs(indraHostOptions())
}

func indraRuntimeCandidates() []string {
	return ocr.RuntimeCandidates(indraHostOptions())
}

func indraIntraOpThreads() int32 {
	return ocr.IntraOpThreads()
}

func indraGet() (*indraEngine, error) {
	indraMu.Lock()
	if indraLoaded && indraErr == nil {
		inst := indraInst
		indraTouchIdleLocked(indraGen)
		indraMu.Unlock()
		return inst, nil
	}
	if indraLoaded && indraErr != nil && time.Since(indraFailedAt) < indraRetryCooldown {
		inst, err := indraInst, indraErr
		indraMu.Unlock()
		return inst, err
	}
	indraMu.Unlock()

	indraLoadMu.Lock()
	defer indraLoadMu.Unlock()

	indraMu.Lock()
	if indraLoaded && indraErr == nil {
		inst := indraInst
		indraTouchIdleLocked(indraGen)
		indraMu.Unlock()
		return inst, nil
	}
	if indraLoaded && indraErr != nil && time.Since(indraFailedAt) < indraRetryCooldown {
		inst, err := indraInst, indraErr
		indraMu.Unlock()
		return inst, err
	}
	gen := indraGen
	loader := indraLoadEngine
	indraMu.Unlock()

	inst, err := loader()

	indraMu.Lock()
	if indraGen != gen {
		indraMu.Unlock()
		if inst != nil {
			inst.Destroy()
		}
		return nil, context.Canceled
	}
	indraInst, indraErr = inst, err
	indraLoaded = true
	if err != nil {
		indraFailedAt = time.Now()
		indraMu.Unlock()
		log.Printf("fastDictionary: Indra OCR unavailable, using Windows OCR: %v", err)
		return inst, err
	}
	indraFailedAt = time.Time{}
	indraTouchIdleLocked(gen)
	indraMu.Unlock()
	return inst, nil
}

func indraLoad() (*indraEngine, error) {
	eng, err := ocr.LoadIndra(indraHostOptions())
	if err != nil {
		return nil, err
	}
	return &indraEngine{inner: eng}, nil
}

func destroyOrtOutputs(out map[string]*ort.Value) {
	ocr.DestroyOrtOutputs(out)
}

func closeIndraOCR() {
	indraMu.Lock()
	indraGen++
	inst := indraInst
	indraInst = nil
	indraLoaded = false
	indraErr = nil
	indraFailedAt = time.Time{}
	if indraIdleTimer != nil {
		indraIdleTimer.Stop()
		indraIdleTimer = nil
	}
	indraMu.Unlock()
	if inst != nil {
		indraLoadMu.Lock()
		inst.Destroy()
		indraLoadMu.Unlock()
	}
}

func closeIndraOCRAsync() {
	indraMu.Lock()
	indraGen++
	inst := indraInst
	indraInst = nil
	indraLoaded = false
	indraErr = nil
	indraFailedAt = time.Time{}
	if indraIdleTimer != nil {
		indraIdleTimer.Stop()
		indraIdleTimer = nil
	}
	indraMu.Unlock()
	if inst != nil {
		go func() {
			defer recoverLog("indra_ocr.go:closeIndraOCRAsync")
			indraLoadMu.Lock()
			inst.Destroy()
			indraLoadMu.Unlock()
		}()
	}
}

func indraRecognize(ctx context.Context, img image.Image) (string, error) {
	e, err := indraGet()
	if err != nil {
		return "", err
	}
	return e.impl().Recognize(ctx, img)
}

func indraAvailable() bool {
	_, err := indraGet()
	return err == nil
}

func indraStatus() string {
	e, err := indraGet()
	if err != nil {
		return "未启用：" + err.Error()
	}
	return e.impl().Status()
}

func isShippedBuild() bool {
	return buildStamp != "" && buildStamp != "dev"
}

func preferCJKRecognizer(s scriptKind, lineHeight float64) bool {
	return ocr.PreferCJKRecognizer(s, lineHeight)
}

func toGray(src image.Image) grayImage {
	return ocr.ToGray(src)
}

func cropLine(page grayImage, box lineBox, height int, window int) ([]float32, int, int) {
	return ocr.CropLine(page, box, height, window)
}

func detPageToInput(page grayImage) ([]float32, int, int, float64) {
	return ocr.DetPageToInput(page)
}

func sortBoxesByY(boxes []lineBox) {
	ocr.SortBoxesByY(boxes)
}

func dropNestedBoxes(boxes []lineBox) []lineBox {
	return ocr.DropNestedBoxes(boxes)
}

func indraDecodeLength(idCount int, lens []int64) int {
	return ocr.DecodeLength(idCount, lens)
}

func decodeIndraIDs(ids []int64, vocab []string) string {
	return ocr.DecodeIDs(ids, vocab)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
