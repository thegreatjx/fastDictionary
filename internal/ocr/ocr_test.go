package ocr

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if raw, err := os.ReadFile(filepath.Join("..", "..", "resources", "spell_en.txt")); err == nil {
		SetSpellData(string(raw))
	}
	os.Exit(m.Run())
}

func TestScriptAndPreferCJK(t *testing.T) {
	if ScriptBase.String() != "base" || ScriptCJK.String() != "cjk" || ScriptKind(99).String() != "unknown" {
		t.Fatal("unexpected ScriptKind.String()")
	}
	if PreferCJKRecognizer(ScriptBase, 12) {
		t.Fatal("small base line should use latin")
	}
	if !PreferCJKRecognizer(ScriptBase, LatinMinHeight) {
		t.Fatal("large base line should prefer cjk")
	}
}

func TestImageDetectAndPreprocess(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 20, G: 20, B: 20, A: 255})
		}
	}
	if !IsDarkBackground(img) {
		t.Fatal("expected dark background")
	}
	padded := AdaptivePad(img)
	if padded.Bounds().Dx() <= 64 || padded.Bounds().Dy() <= 32 {
		t.Fatalf("unexpected padded bounds: %v", padded.Bounds())
	}
	if ColorDistance(img).Bounds().Dx() != 64 || BackgroundSubtract(img).Bounds().Dx() != 64 {
		t.Fatal("unexpected preprocessed bounds")
	}

	g := ToGray(img)
	ink, ph, pw, scale := DetPageToInput(g)
	if len(ink) != ph*pw || scale <= 0 {
		t.Fatalf("unexpected DetPageToInput output: len=%d ph=%d pw=%d scale=%v", len(ink), ph, pw, scale)
	}

	boxes := []LineBox{
		{X0: 100, Y0: 10, X1: 180, Y1: 30},
		{X0: 10, Y0: 12, X1: 80, Y1: 32},
		{X0: 15, Y0: 14, X1: 40, Y1: 26},
	}
	kept := DropNestedBoxes(boxes)
	if len(kept) != 2 {
		t.Fatalf("DropNestedBoxes len = %d, want 2", len(kept))
	}
	SortBoxesByY(kept)
	if kept[0].X0 > kept[1].X0 {
		t.Fatalf("SortBoxesByY did not sort same visual row left-to-right: %+v", kept)
	}
}

func TestSpellAndTextScoring(t *testing.T) {
	if !HasSpellWord("dictionary") {
		t.Fatal("expected dictionary in spell list")
	}
	if got := FixDoubledLettersAll("thhe quickk"); got != "the quick" {
		t.Fatalf("FixDoubledLettersAll = %q, want %q", got, "the quick")
	}
	if ScoreText("hello world") <= ScoreText("□") {
		t.Fatal("expected clean text to score higher")
	}
}

func TestIndraEnvOverrideBlockedWhenShipped(t *testing.T) {
	t.Setenv(ModelDirEnv, `C:\evil\models`)
	t.Setenv(RuntimeEnv, `C:\evil\onnxruntime.dll`)
	opts := IndraOptions{IsShippedBuild: func() bool { return true }}
	for _, d := range LookupDirs(opts) {
		if strings.EqualFold(d, `C:\evil\models`) {
			t.Fatal("shipped build must ignore model dir env")
		}
	}
	for _, c := range RuntimeCandidates(opts) {
		if strings.EqualFold(c, `C:\evil\onnxruntime.dll`) {
			t.Fatal("shipped build must ignore runtime env")
		}
	}
}

func TestIndraEngineAcquireDestroyAndManagerIdle(t *testing.T) {
	e := &IndraEngine{}
	if !e.Acquire() {
		t.Fatal("Acquire failed")
	}
	done := make(chan struct{})
	go func() {
		e.Destroy()
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("Destroy returned while acquired")
	case <-time.After(20 * time.Millisecond):
	}
	e.Release()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Destroy timed out")
	}

	var loads atomic.Int32
	m := NewIndraManager(IndraOptions{})
	m.IdleTTL = 30 * time.Millisecond
	m.Loader = func() (*IndraEngine, error) {
		loads.Add(1)
		return &IndraEngine{}, nil
	}
	defer m.Close()

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := m.Get(); err != nil {
				t.Errorf("Get failed: %v", err)
			}
		}()
	}
	wg.Wait()
	if loads.Load() != 1 {
		t.Fatalf("loads = %d, want 1", loads.Load())
	}

	time.Sleep(80 * time.Millisecond)
	if _, err := m.Get(); err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if loads.Load() != 2 {
		t.Fatalf("loads after idle = %d, want 2", loads.Load())
	}
}

func TestRuntimeCandidatesForAllPlatforms(t *testing.T) {
	t.Setenv(RuntimeEnv, "")
	opts := IndraOptions{IsShippedBuild: func() bool { return true }}
	cases := []struct {
		goos    string
		wantLib string
	}{
		{"windows", "onnxruntime.dll"},
		{"darwin", "libonnxruntime.dylib"},
		{"linux", "libonnxruntime.so"},
		{"android", "libonnxruntime.so"},
	}
	for _, tc := range cases {
		cands := runtimeCandidatesForOS(tc.goos, opts)
		if len(cands) == 0 {
			t.Fatalf("runtimeCandidatesForOS(%s) returned empty", tc.goos)
		}
		foundLib := false
		for _, c := range cands {
			if filepath.Base(c) == tc.wantLib {
				foundLib = true
			}
			if filepath.Base(c) != tc.wantLib {
				t.Errorf("runtimeCandidatesForOS(%s) returned wrong lib %q, want %q", tc.goos, c, tc.wantLib)
			}
		}
		if !foundLib {
			t.Errorf("runtimeCandidatesForOS(%s) missing %s: %v", tc.goos, tc.wantLib, cands)
		}
	}
}
