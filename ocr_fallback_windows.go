//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo"
)

func ensureOCRScript() (string, error) {
	cacheDir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return "", err
	}
	ocrDir := filepath.Join(cacheDir, "ocr")
	if err := os.MkdirAll(ocrDir, 0755); err != nil {
		return "", err
	}
	scriptPath := filepath.Join(ocrDir, "ocr.ps1")
	data, err := os.ReadFile("resources/ocr.ps1")
	if err != nil {
		resDir, err2 := mygo.App.Path(mygo.PathResources)
		if err2 != nil {
			return "", err
		}
		data, err = os.ReadFile(filepath.Join(resDir, "resources", "ocr.ps1"))
		if err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(scriptPath, data, 0644); err != nil {
		return "", err
	}
	return scriptPath, nil
}

func platformFallbackOCR(ctx context.Context, path, language string) (string, error) {
	return windowsRecognizeFileIn(ctx, path, language)
}

func windowsRecognizeFileIn(ctx context.Context, path, language string) (string, error) {
	scriptPath, err := ensureOCRScript()
	if err != nil {
		return "", fmt.Errorf("准备本地 OCR 失败：%w", err)
	}

	prep, err := prepareOCRImageDetailed(path)
	if err != nil {
		return "", err
	}
	defer prep.Cleanup()
	ocrPath := prep.Path

	if language == "" {
		language = "auto"
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass",
		"-File", scriptPath, "-ImagePath", ocrPath, "-Language", language)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", fmt.Errorf("本地识别已取消或超时，可以重试或重新截图")
	}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			message := strings.TrimSpace(string(ee.Stderr))
			if line, _, found := strings.Cut(message, "\n"); found {
				message = strings.TrimSpace(line)
			}
			if message == "" {
				message = err.Error()
			}
			return "", fmt.Errorf("本地识别失败：%s", message)
		}
		return "", fmt.Errorf("无法启动本地识别：%w", err)
	}
	text := CleanOcrText(unwrapOCRText(string(out)))
	if text == "" {
		return "", fmt.Errorf("%s", ocrEmptyTextMessage(prep.Degraded))
	}
	return text, nil
}
