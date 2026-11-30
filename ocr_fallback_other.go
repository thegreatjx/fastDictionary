//go:build !windows

package main

import (
	"context"
	"fmt"
)

func platformFallbackOCR(_ context.Context, _, _ string) (string, error) {
	return "", fmt.Errorf("离线 OCR 引擎未就绪，请检查模型与 ONNX Runtime 或启用 AI 识图")
}
