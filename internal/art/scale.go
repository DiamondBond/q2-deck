// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package art

import (
	"image"
	"image/color"
)

// fit is a w×h picture's size scaled down to fit in a size×size square, its shape kept; never larger.
func fit(w, h, size int) (int, int) {
	switch {
	case w <= size && h <= size:
		return w, h
	case w >= h:
		return size, max(1, h*size/w)
	default:
		return max(1, w*size/h), size
	}
}

// scale is img shrunk to w×h with a box filter: each pixel the mean of the source pixels it
// covers, in integers, one source row at a time.
func scale(img image.Image, w, h int) *image.RGBA {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	col := make([]int, sw) // each source column's target column
	cols := make([]uint32, w)
	for x := range col {
		col[x] = x * w / sw
		cols[col[x]]++
	}
	acc := make([]uint32, w*3)
	row := make([]uint8, sw*3)
	ty, rows := 0, uint32(0)
	flush := func() {
		if rows == 0 {
			return
		}
		o := out.Pix[ty*out.Stride:]
		for x := 0; x < w; x++ {
			n := cols[x] * rows
			for c := 0; c < 3; c++ {
				o[x*4+c] = uint8((acc[x*3+c] + n/2) / n)
				acc[x*3+c] = 0
			}
			o[x*4+3] = 0xFF
		}
		rows = 0
	}
	for y := 0; y < sh; y++ {
		if t := y * h / sh; t != ty {
			flush()
			ty = t
		}
		readRow(img, b.Min.Y+y, row)
		for x := 0; x < sw; x++ {
			a := col[x] * 3
			acc[a] += uint32(row[x*3])
			acc[a+1] += uint32(row[x*3+1])
			acc[a+2] += uint32(row[x*3+2])
		}
		rows++
	}
	flush()
	return out
}

// readRow is row y of img as RGB bytes, read straight from the pixel buffers of the types the
// decoders make; a transparent pixel is taken over black.
func readRow(img image.Image, y int, row []uint8) {
	b := img.Bounds()
	switch m := img.(type) {
	case *image.YCbCr:
		for x := 0; x < b.Dx(); x++ {
			yi, ci := m.YOffset(b.Min.X+x, y), m.COffset(b.Min.X+x, y)
			row[x*3], row[x*3+1], row[x*3+2] = color.YCbCrToRGB(m.Y[yi], m.Cb[ci], m.Cr[ci])
		}
	case *image.Gray:
		p := m.Pix[m.PixOffset(b.Min.X, y):]
		for x := 0; x < b.Dx(); x++ {
			row[x*3], row[x*3+1], row[x*3+2] = p[x], p[x], p[x]
		}
	case *image.RGBA:
		p := m.Pix[m.PixOffset(b.Min.X, y):]
		for x := 0; x < b.Dx(); x++ {
			row[x*3], row[x*3+1], row[x*3+2] = p[x*4], p[x*4+1], p[x*4+2]
		}
	case *image.NRGBA:
		p := m.Pix[m.PixOffset(b.Min.X, y):]
		for x := 0; x < b.Dx(); x++ {
			a := uint32(p[x*4+3])
			for c := 0; c < 3; c++ {
				row[x*3+c] = uint8(uint32(p[x*4+c]) * a / 255)
			}
		}
	case *image.CMYK:
		p := m.Pix[m.PixOffset(b.Min.X, y):]
		for x := 0; x < b.Dx(); x++ {
			row[x*3], row[x*3+1], row[x*3+2] = color.CMYKToRGB(p[x*4], p[x*4+1], p[x*4+2], p[x*4+3])
		}
	default:
		for x := 0; x < b.Dx(); x++ {
			r, g, bl, _ := img.At(b.Min.X+x, y).RGBA()
			row[x*3], row[x*3+1], row[x*3+2] = uint8(r>>8), uint8(g>>8), uint8(bl>>8)
		}
	}
}
