package main

import (
	"fastDictionary/internal/ocr"
	"image"
)

const (
	ocrMinEdgePad         = ocr.MinEdgePad
	ocrMaxEdgePad         = ocr.MaxEdgePad
	ocrPadRatio           = ocr.PadRatio
	ocrLowContrast        = ocr.LowContrast
	ocrDarkBackground     = ocr.DarkBackground
	ocrColorSpread        = ocr.ColorSpread
	ocrMinAdaptiveDistMax = ocr.MinAdaptiveDistMax
)

type ocrImageStats = ocr.ImageStats

func flattenRGBA(src image.Image) *image.RGBA {
	return ocr.FlattenRGBA(src)
}

func adaptivePadForOCR(src image.Image) image.Image {
	return ocr.AdaptivePad(src)
}

func isDarkBackgroundImage(src image.Image) bool {
	return ocr.IsDarkBackground(src)
}

func colorDistanceForOCR(src image.Image) image.Image {
	return ocr.ColorDistance(src)
}

func backgroundSubtractForOCR(src image.Image) image.Image {
	return ocr.BackgroundSubtract(src)
}

func inspectOCRImage(src image.Image) ocrImageStats {
	return ocr.InspectImage(src)
}

func needsColorRetry(src image.Image) bool {
	return ocr.NeedsColorRetry(src)
}

func isSuspiciousOCRText(text string) bool {
	return ocr.IsSuspiciousText(text)
}

func scoreOCRText(text string) int {
	return ocr.ScoreText(text)
}

func borderMedianRGB(src *image.RGBA) [3]int {
	return ocr.BorderMedianRGB(src)
}

func clampByte(v int) uint8 {
	return ocr.ClampByte(v)
}
