package ocr

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	xdraw "golang.org/x/image/draw"
)

const (
	MinEdgePad         = 24
	MaxEdgePad         = 64
	PadRatio           = 0.30
	LowContrast        = 95
	DarkBackground     = 100
	ColorSpread        = 25
	MinAdaptiveDistMax = 48.0
)

func isCJK(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x3040 && r <= 0x309F) ||
		(r >= 0x30A0 && r <= 0x30FF) ||
		(r >= 0xAC00 && r <= 0xD7AF)
}

func isCJKPunctuation(r rune) bool {
	return (r >= 0x3000 && r <= 0x303F) ||
		(r >= 0xFF00 && r <= 0xFFEF) ||
		(r >= 0xFE30 && r <= 0xFE4F)
}

func removeCJKSeparation(s string) string {
	runes := []rune(s)
	out := make([]rune, 0, len(runes))
	for i, r := range runes {
		if r == ' ' && i > 0 && i+1 < len(runes) &&
			(isCJK(runes[i-1]) || isCJKPunctuation(runes[i-1])) &&
			(isCJK(runes[i+1]) || isCJKPunctuation(runes[i+1])) {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

func removeZeroWidthChars(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\u200B', '\u200C', '\u200D', '\u2060', '\uFEFF', '\uFFFC', '\u00AD':
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func CleanText(s string) string {
	if s == "" {
		return ""
	}
	s = removeZeroWidthChars(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		ln = strings.Join(strings.Fields(ln), " ")
		lines[i] = removeCJKSeparation(ln)
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func isOpaqueRGBA(img *image.RGBA) bool {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := 3; x < len(row); x += 4 {
			if row[x] != 255 {
				return false
			}
		}
	}
	return true
}

func FlattenRGBA(src image.Image) *image.RGBA {
	b := src.Bounds()
	if rgba, ok := src.(*image.RGBA); ok && b.Min.X == 0 && b.Min.Y == 0 && isOpaqueRGBA(rgba) {
		return rgba
	}
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), &image.Uniform{C: color.RGBA{R: 255, G: 255, B: 255, A: 255}}, image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), src, b.Min, draw.Over)
	return out
}

func AdaptivePad(src image.Image) image.Image {
	flat := FlattenRGBA(src)
	w, h := flat.Bounds().Dx(), flat.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return flat
	}
	pad := int(float64(minInt(w, h)) * PadRatio)
	if pad < MinEdgePad {
		pad = MinEdgePad
	}
	if pad > MaxEdgePad {
		pad = MaxEdgePad
	}
	outW, outH := w+2*pad, h+2*pad
	out := image.NewRGBA(image.Rect(0, 0, outW, outH))
	draw.Draw(out, image.Rect(pad, pad, pad+w, pad+h), flat, flat.Bounds().Min, draw.Src)

	topRow := flat.Pix[:w*4]
	botRow := flat.Pix[(h-1)*flat.Stride : (h-1)*flat.Stride+w*4]
	for y := 0; y < pad; y++ {
		dstTop := out.Pix[y*out.Stride+pad*4 : y*out.Stride+(pad+w)*4]
		copy(dstTop, topRow)
		dstBot := out.Pix[(pad+h+y)*out.Stride+pad*4 : (pad+h+y)*out.Stride+(pad+w)*4]
		copy(dstBot, botRow)
	}
	for y := 0; y < outH; y++ {
		sy := y - pad
		if sy < 0 {
			sy = 0
		} else if sy >= h {
			sy = h - 1
		}
		srcRow := flat.Pix[sy*flat.Stride : sy*flat.Stride+w*4]
		lr, lg, lb, la := srcRow[0], srcRow[1], srcRow[2], srcRow[3]
		rr, rg, rb, ra := srcRow[(w-1)*4], srcRow[(w-1)*4+1], srcRow[(w-1)*4+2], srcRow[(w-1)*4+3]
		dstRow := out.Pix[y*out.Stride : y*out.Stride+outW*4]
		for x := 0; x < pad; x++ {
			li := x * 4
			dstRow[li], dstRow[li+1], dstRow[li+2], dstRow[li+3] = lr, lg, lb, la
			ri := (pad + w + x) * 4
			dstRow[ri], dstRow[ri+1], dstRow[ri+2], dstRow[ri+3] = rr, rg, rb, ra
		}
	}
	return out
}

func distanceMapToPaper(dists []uint8, w, h int, floor float64) *image.RGBA {
	var allHist [256]int
	var fgHist [256]int
	fgN := 0
	floorByte := uint8(math.Ceil(floor))
	for _, d := range dists {
		allHist[d]++
		if d > floorByte {
			fgHist[d]++
			fgN++
		}
	}
	dMax := HistPercentile(&allHist, len(dists), 0.98)
	if fgN >= 16 {
		if fgP98 := HistPercentile(&fgHist, fgN, 0.98); fgP98 > dMax {
			dMax = fgP98
		}
	}
	if dMax < MinAdaptiveDistMax {
		dMax = MinAdaptiveDistMax
	}
	span := dMax - floor
	if span < 1 {
		span = 1
	}

	var lut [256]uint8
	for d := 0; d < 256; d++ {
		t := (float64(d) - floor) / span
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		lut[d] = uint8(math.Round(255 * (1 - t)))
	}

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		dRow := out.Pix[y*out.Stride : y*out.Stride+w*4]
		base := y * w
		for x := 0; x < w; x++ {
			v := lut[dists[base+x]]
			off := x * 4
			dRow[off], dRow[off+1], dRow[off+2], dRow[off+3] = v, v, v, 255
		}
	}
	return out
}

func IsDarkBackground(src image.Image) bool {
	flat := FlattenRGBA(src)
	w, h := flat.Bounds().Dx(), flat.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return false
	}
	bg := BorderMedianRGB(flat)
	lum := (299*bg[0] + 587*bg[1] + 114*bg[2]) / 1000
	return lum < DarkBackground
}

func ColorDistance(src image.Image) image.Image {
	flat := FlattenRGBA(src)
	w, h := flat.Bounds().Dx(), flat.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return flat
	}
	bg := BorderMedianRGB(flat)
	bgR, bgG, bgB := bg[0], bg[1], bg[2]
	dists := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		sRow := flat.Pix[y*flat.Stride : y*flat.Stride+w*4]
		base := y * w
		for x := 0; x < w; x++ {
			i := x * 4
			dr := absInt(int(sRow[i]) - bgR)
			dg := absInt(int(sRow[i+1]) - bgG)
			db := absInt(int(sRow[i+2]) - bgB)
			dists[base+x] = uint8(maxInt(dr, maxInt(dg, db)))
		}
	}
	return distanceMapToPaper(dists, w, h, 6.0)
}

func BackgroundSubtract(src image.Image) image.Image {
	flat := FlattenRGBA(src)
	w, h := flat.Bounds().Dx(), flat.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return flat
	}
	small := image.NewRGBA(image.Rect(0, 0, maxInt(1, w/8), maxInt(1, h/8)))
	xdraw.BiLinear.Scale(small, small.Bounds(), flat, flat.Bounds(), xdraw.Src, nil)
	smooth := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.BiLinear.Scale(smooth, smooth.Bounds(), small, small.Bounds(), xdraw.Src, nil)

	dists := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		sRow := flat.Pix[y*flat.Stride : y*flat.Stride+w*4]
		bRow := smooth.Pix[y*smooth.Stride : y*smooth.Stride+w*4]
		base := y * w
		for x := 0; x < w; x++ {
			i := x * 4
			dr := absInt(int(sRow[i]) - int(bRow[i]))
			dg := absInt(int(sRow[i+1]) - int(bRow[i+1]))
			db := absInt(int(sRow[i+2]) - int(bRow[i+2]))
			dists[base+x] = uint8(maxInt(dr, maxInt(dg, db)))
		}
	}
	return distanceMapToPaper(dists, w, h, 6.0)
}

type ImageStats struct {
	DynamicRange float64
	Background   float64
	ColorSpread  float64
}

func InspectImage(src image.Image) ImageStats {
	flat := FlattenRGBA(src)
	w, h := flat.Bounds().Dx(), flat.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return ImageStats{}
	}
	var hist [256]int
	n := w * h
	spreadSum := 0
	for y := 0; y < h; y++ {
		row := flat.Pix[y*flat.Stride : y*flat.Stride+w*4]
		for i := 0; i < w*4; i += 4 {
			r, g, b := int(row[i]), int(row[i+1]), int(row[i+2])
			hist[(299*r+587*g+114*b)/1000]++
			spreadSum += maxInt(r, maxInt(g, b)) - minInt(r, minInt(g, b))
		}
	}
	bg := BorderMedianRGB(flat)
	background := (299*bg[0] + 587*bg[1] + 114*bg[2]) / 1000
	return ImageStats{
		DynamicRange: HistPercentile(&hist, n, 0.98) - HistPercentile(&hist, n, 0.02),
		Background:   float64(background),
		ColorSpread:  float64(spreadSum) / float64(n),
	}
}

func NeedsColorRetry(src image.Image) bool {
	s := InspectImage(src)
	return s.DynamicRange < LowContrast || s.Background < DarkBackground || s.ColorSpread > ColorSpread
}

func IsSuspiciousText(text string) bool {
	clean := CleanText(text)
	if clean == "" || strings.ContainsAny(clean, "\uFFFD□") {
		return true
	}
	lines := strings.Split(clean, "\n")
	isolatedASCII := 0
	short := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		runes := []rune(trimmed)
		length := len(runes)
		if length == 1 && runes[0] <= unicode.MaxASCII && unicode.IsLetter(runes[0]) {
			isolatedASCII++
		}
		if length <= 2 {
			short++
		}
	}
	if len(lines) > 1 && isolatedASCII > 0 {
		return true
	}
	if len(lines) >= 4 && short*2 >= len(lines) {
		return true
	}
	fields := strings.Fields(clean)
	if len(fields) == 0 {
		return false
	}
	checkedLower, unknownLower := 0, 0
	for i, field := range fields {
		core, _ := SplitTrailingPunct(field)
		if len(core) < 3 || !isASCIIWord(core) {
			continue
		}
		if core != strings.ToLower(core) {
			continue
		}
		checkedLower++
		if !HasSpellWord(core) {
			if i == 0 {
				return true
			}
			unknownLower++
		}
	}
	if checkedLower == 0 {
		return false
	}
	if checkedLower <= 4 {
		return unknownLower >= 1
	}
	return unknownLower*4 >= checkedLower
}

func ScoreText(text string) int {
	clean := CleanText(text)
	score := utf8.RuneCountInString(clean)
	score -= 60 * (strings.Count(clean, "\uFFFD") + strings.Count(clean, "□"))
	lines := strings.Split(clean, "\n")
	if len(lines) > 1 {
		for _, line := range lines {
			if utf8.RuneCountInString(strings.TrimSpace(line)) == 1 {
				score -= 25
			}
		}
	}
	for _, word := range strings.Fields(clean) {
		core, _ := SplitTrailingPunct(word)
		if len(core) < 3 || !isASCIIWord(core) {
			continue
		}
		if HasSpellWord(strings.ToLower(core)) {
			score += 8
		}
	}
	return score
}

func BorderMedianRGB(src *image.RGBA) [3]int {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return [3]int{255, 255, 255}
	}
	capN := 2 * (w + h)
	channels := [3][]int{
		make([]int, 0, capN),
		make([]int, 0, capN),
		make([]int, 0, capN),
	}
	addPix := func(pix []uint8, off int) {
		channels[0] = append(channels[0], int(pix[off]))
		channels[1] = append(channels[1], int(pix[off+1]))
		channels[2] = append(channels[2], int(pix[off+2]))
	}
	topRow := src.Pix[:w*4]
	botRow := src.Pix[(h-1)*src.Stride : (h-1)*src.Stride+w*4]
	for x := 0; x < w; x++ {
		off := x * 4
		addPix(topRow, off)
		if h > 1 {
			addPix(botRow, off)
		}
	}
	for y := 0; y < h; y++ {
		row := src.Pix[y*src.Stride : y*src.Stride+w*4]
		addPix(row, 0)
		if w > 1 {
			addPix(row, (w-1)*4)
		}
	}
	var out [3]int
	for i, values := range channels {
		sort.Ints(values)
		out[i] = values[len(values)/2]
	}
	return out
}

func isASCIIWord(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII || !unicode.IsLetter(r) {
			return false
		}
	}
	return s != ""
}

func ClampByte(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
