package ocr

import (
	"math"
	"sort"
)

const (
	detCoreXShrink   = 0.15
	detOutStride     = 2
	detInputMultiple = 32
	detLongSide      = 1024
	detThresh        = 0.5
	detMinArea       = 2
)

func DetPageToInput(page GrayImage) ([]float32, int, int, float64) {
	scale := float64(detLongSide) / float64(maxInt(page.H, page.W))
	nh := maxInt(1, int(math.Round(float64(page.H)*scale)))
	nw := maxInt(1, int(math.Round(float64(page.W)*scale)))
	small := ResizeGray(page, nw, nh)
	dark, _, med, _, ok := LineGrayStats(small, LineBox{X0: 0, Y0: 0, X1: float64(nw - 1), Y1: float64(nh - 1)})
	bg := float32(0)
	invScale := float32(1)
	if dark && ok && med > 0 && med < 180 {
		bg = float32(med) / 255
		invScale = 1 / (1 - bg)
	}

	ph := int(math.Ceil(float64(nh)/detInputMultiple)) * detInputMultiple
	pw := int(math.Ceil(float64(nw)/detInputMultiple)) * detInputMultiple

	ink := make([]float32, ph*pw)
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			v := float32(small.Pix[y*nw+x]) / 255
			if dark {
				val := (v - bg) * invScale
				if val < 0 {
					val = 0
				} else if val > 1 {
					val = 1
				}
				ink[y*pw+x] = val
			} else {
				ink[y*pw+x] = 1 - v
			}
		}
	}
	return ink, ph, pw, scale
}

func DetDecode(out []float32, h, w int, scale float64) []LineBox {
	if len(out) < 3*h*w {
		return nil
	}
	core := out[:h*w]
	upDist := out[h*w : 2*h*w]
	dnDist := out[2*h*w : 3*h*w]

	logitThresh := float32(math.Log(detThresh / (1 - detThresh)))
	mask := make([]bool, h*w)
	for i := 0; i < h*w; i++ {
		mask[i] = core[i] > logitThresh
	}

	comps := connectedComponents4(mask, h, w)
	boxes := make([]LineBox, 0, len(comps))
	for _, c := range comps {
		if c.area < detMinArea {
			continue
		}
		var sumTop, sumBot, sumProb float64
		for _, idx := range c.pixels {
			y := float64(idx/w) + 0.5
			sumTop += y*detOutStride - float64(upDist[idx])
			sumBot += y*detOutStride + float64(dnDist[idx])
			sumProb += float64(sigmoid(core[idx]))
		}
		n := float64(len(c.pixels))
		y0 := sumTop / n
		y1 := sumBot / n
		if y1 <= y0 {
			y1 = y0 + 1
		}

		lh := math.Max(1, y1-y0)
		ex := math.Min(detCoreXShrink*lh, 0.5*lh)
		x0 := float64(c.minX*detOutStride) - ex
		x1 := float64((c.maxX+1)*detOutStride) + ex

		boxes = append(boxes, LineBox{
			X0: x0 / scale, Y0: y0 / scale,
			X1: x1 / scale, Y1: y1 / scale,
			Score: sumProb / n,
		})
	}
	return boxes
}

func sigmoid(x float32) float32 {
	return 1 / (1 + float32(math.Exp(-float64(x))))
}

type component struct {
	pixels     []int
	area       int
	minX, maxX int
	minY, maxY int
}

func connectedComponents4(mask []bool, h, w int) []component {
	seen := make([]bool, h*w)
	stack := make([]int, 0, 256)
	var comps []component

	for start := 0; start < h*w; start++ {
		if !mask[start] || seen[start] {
			continue
		}
		c := component{minX: w, minY: h, maxX: -1, maxY: -1}
		stack = stack[:0]
		stack = append(stack, start)
		seen[start] = true

		for len(stack) > 0 {
			idx := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			c.pixels = append(c.pixels, idx)
			x, y := idx%w, idx/w
			if x < c.minX {
				c.minX = x
			}
			if x > c.maxX {
				c.maxX = x
			}
			if y < c.minY {
				c.minY = y
			}
			if y > c.maxY {
				c.maxY = y
			}
			if x > 0 {
				if n := idx - 1; mask[n] && !seen[n] {
					seen[n] = true
					stack = append(stack, n)
				}
			}
			if x+1 < w {
				if n := idx + 1; mask[n] && !seen[n] {
					seen[n] = true
					stack = append(stack, n)
				}
			}
			if y > 0 {
				if n := idx - w; mask[n] && !seen[n] {
					seen[n] = true
					stack = append(stack, n)
				}
			}
			if y+1 < h {
				if n := idx + w; mask[n] && !seen[n] {
					seen[n] = true
					stack = append(stack, n)
				}
			}
		}
		c.area = len(c.pixels)
		comps = append(comps, c)
	}
	return comps
}

func SortBoxesByY(boxes []LineBox) {
	if len(boxes) < 2 {
		return
	}
	sort.Slice(boxes, func(i, j int) bool {
		ci := (boxes[i].Y0 + boxes[i].Y1) / 2
		cj := (boxes[j].Y0 + boxes[j].Y1) / 2
		if ci != cj {
			return ci < cj
		}
		return boxes[i].X0 < boxes[j].X0
	})

	type visualRow struct {
		anchorY0, anchorY1 float64
		y0, y1             float64
		items              []LineBox
	}
	var rows []visualRow
	for _, b := range boxes {
		bh := math.Max(1, b.Y1-b.Y0)
		placed := false
		for i := range rows {
			rh := math.Max(1, rows[i].y1-rows[i].y0)
			overlap := math.Min(b.Y1, rows[i].y1) - math.Max(b.Y0, rows[i].y0)
			ah := math.Max(1, rows[i].anchorY1-rows[i].anchorY0)
			anchorOverlap := math.Min(b.Y1, rows[i].anchorY1) - math.Max(b.Y0, rows[i].anchorY0)
			if overlap >= 0.5*math.Min(bh, rh) && anchorOverlap >= 0.35*math.Min(bh, ah) {
				n := float64(len(rows[i].items))
				rows[i].y0 = (rows[i].y0*n + b.Y0) / (n + 1)
				rows[i].y1 = (rows[i].y1*n + b.Y1) / (n + 1)
				rows[i].items = append(rows[i].items, b)
				placed = true
				break
			}
		}
		if !placed {
			rows = append(rows, visualRow{anchorY0: b.Y0, anchorY1: b.Y1, y0: b.Y0, y1: b.Y1, items: []LineBox{b}})
		}
	}

	sort.Slice(rows, func(i, j int) bool {
		return (rows[i].y0+rows[i].y1)/2 < (rows[j].y0+rows[j].y1)/2
	})

	idx := 0
	for _, row := range rows {
		sort.Slice(row.items, func(i, j int) bool {
			if row.items[i].X0 != row.items[j].X0 {
				return row.items[i].X0 < row.items[j].X0
			}
			return row.items[i].Y0 < row.items[j].Y0
		})
		for _, b := range row.items {
			boxes[idx] = b
			idx++
		}
	}
}

func DropNestedBoxes(boxes []LineBox) []LineBox {
	if len(boxes) < 2 {
		return boxes
	}
	keep := make([]LineBox, 0, len(boxes))
	for i, b := range boxes {
		covered := false
		for j, other := range boxes {
			if i == j {
				continue
			}
			bigger := (other.X1-other.X0)*(other.Y1-other.Y0) > (b.X1-b.X0)*(b.Y1-b.Y0)
			if !bigger {
				continue
			}
			ox := math.Min(b.X1, other.X1) - math.Max(b.X0, other.X0)
			oy := math.Min(b.Y1, other.Y1) - math.Max(b.Y0, other.Y0)
			if ox <= 0 || oy <= 0 {
				continue
			}
			area := (b.X1 - b.X0) * (b.Y1 - b.Y0)
			if area > 0 && (ox*oy)/area > 0.6 {
				covered = true
				break
			}
		}
		if !covered {
			keep = append(keep, b)
		}
	}
	return keep
}
