// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package sim

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"
	"time"

	"github.com/DiamondBond/q2-deck/internal/screen"
)

// The simulator's screen is drawn over two of Q2 Pod's screenshots (q2-pod's assets/screenshots,
// Classic): Home, whose rows are cut out and drawn again with the selection where it now is, and
// Now Playing, with the song's text, times and progress drawn in over the screenshot's.

//go:embed screens/*.png
var screenFiles embed.FS

// Home's layout in the screenshot: a 32 px row each, the first selected, in the left pane.
const (
	barTop  = 26
	rowH    = 32
	paneW   = 187
	homeRow = 7
	chevron = 160 // the selected row's chevron starts here
	titleW  = 240 // the title bar's title, left of its icons
)

// Now Playing's: the text beside the cover, the times and the progress bar.
const (
	textX, textTop, textBottom = 205, 62, 172
	barX0, barX1, barY0, barY1 = 67, 308, 271, 291
	timeY0, timeY1             = 266, 294
)

var homeRows = []string{"Now Playing", "Library", "Cover Flow", "Folder", "Rockbox", "Streaming", "Settings"}

type art struct {
	home, now *image.RGBA
	selBar    [rowH]color.RGBA          // the selection bar's colour down each row
	ink       [homeRow][]uint8          // each Home row's text as coverage, paneW × rowH
	chev      [rowH][]color.RGBA        // the chevron, as drawn on the bar
	barFull   [barY1 - barY0]color.RGBA // a filled progress bar's column
	barEmpty  [barY1 - barY0]color.RGBA // an empty one's
}

var (
	artOnce sync.Once
	theArt  *art
)

func loadPNG(name string) *image.RGBA {
	b, _ := screenFiles.ReadFile("screens/" + name)
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		panic("sim: " + name + ": " + err.Error())
	}
	out := image.NewRGBA(image.Rect(0, 0, screen.W, screen.H))
	draw.Draw(out, out.Bounds(), img, image.Point{}, draw.Src)
	return out
}

func lum(c color.RGBA) int { return (int(c.R)*3 + int(c.G)*6 + int(c.B)) / 10 }

// assets decodes the screenshots once and cuts out what is drawn again.
func assets() *art {
	artOnce.Do(func() {
		a := &art{home: loadPNG("home.png"), now: loadPNG("now.png")}
		for y := 0; y < rowH; y++ {
			a.selBar[y] = a.home.RGBAAt(3, barTop+y)
			a.chev[y] = make([]color.RGBA, paneW-chevron)
			for x := chevron; x < paneW; x++ {
				a.chev[y][x-chevron] = a.home.RGBAAt(x, barTop+y)
			}
		}
		for i := 0; i < homeRow; i++ {
			a.ink[i] = make([]uint8, paneW*rowH)
			for y := 0; y < rowH; y++ {
				for x := 0; x < paneW; x++ {
					l := lum(a.home.RGBAAt(x, barTop+i*rowH+y))
					var v int
					if i == 0 { // white text on the bar
						if x >= chevron {
							continue
						}
						bl := lum(a.selBar[y])
						if bl < 250 {
							v = (l - bl) * 255 / (255 - bl)
						}
					} else {
						v = 255 - l
					}
					a.ink[i][y*paneW+x] = uint8(min(max(v, 0), 255))
				}
			}
		}
		for y := barY0; y < barY1; y++ {
			a.barFull[y-barY0] = a.now.RGBAAt(72, y)
			a.barEmpty[y-barY0] = a.now.RGBAAt(200, y)
		}
		theArt = a
	})
	return theArt
}

var (
	white = color.RGBA{255, 255, 255, 255}
	black = color.RGBA{0, 0, 0, 255}
	grey  = color.RGBA{110, 110, 110, 255}
)

func mix(a, b color.RGBA, t uint8) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8((int(x)*(255-int(t)) + int(y)*int(t)) / 255) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(img, r, &image.Uniform{c}, image.Point{}, draw.Src)
}

// drawRow draws a list row at top, selected or not: a Home row's own text (ink), or text in the font.
func (a *art) drawRow(img *image.RGBA, top, width int, selected bool, ink []uint8, text string) {
	for y := 0; y < rowH; y++ {
		bg, fg := white, black
		if selected {
			bg, fg = a.selBar[y], white
		}
		for x := 0; x < width; x++ {
			c := bg
			if ink != nil && x < paneW {
				c = mix(bg, fg, ink[y*paneW+x])
			}
			img.SetRGBA(x, top+y, c)
		}
		if selected {
			for x := chevron; x < paneW && x < width; x++ {
				img.SetRGBA(x+width-paneW, top+y, a.chev[y][x-chevron])
			}
		}
	}
	if ink == nil {
		fg := black
		if selected {
			fg = white
		}
		drawText(img, 16, top+9, 2, fg, fitText(text, 2, width-50))
	}
}

// render draws the simulator's screen as it now is. The caller holds the simulator's lock.
func (s *Sim) render(img *image.RGBA) {
	a := assets()
	switch s.ui.page {
	case pageHome:
		copy(img.Pix, a.home.Pix)
		for i := 0; i < homeRow; i++ {
			a.drawRow(img, barTop+i*rowH, paneW, i == s.ui.homeSel, a.ink[i], "")
		}
	case pageList:
		copy(img.Pix[:barTop*img.Stride], a.home.Pix[:barTop*img.Stride])
		for y := 0; y < barTop-2; y++ { // the title bar's gradient over Home's title, left of the icons
			c := a.home.RGBAAt(5, y)
			for x := 0; x < titleW; x++ {
				img.SetRGBA(x, y, c)
			}
		}
		title := fitText(homeRows[s.ui.homeSel], 2, titleW-16)
		drawText(img, (titleW-textWidth(title, 2))/2, 6, 2, black, title)
		fill(img, image.Rect(0, barTop, screen.W, screen.H), white)
		albums := s.lib.Albums()
		for i := 0; i < visibleRows; i++ {
			n := s.ui.listTop + i
			if n >= len(albums) {
				break
			}
			a.drawRow(img, barTop+i*rowH, screen.W, n == s.ui.listSel, nil, albumName(albums[n]))
		}
	case pageNow:
		copy(img.Pix, a.now.Pix)
		s.drawNow(img, a)
	}
}

const visibleRows = (screen.H - barTop) / rowH

func albumName(songs []Song) string {
	if len(songs) == 0 {
		return ""
	}
	return songs[0].Album
}

func clock(ms int) string { return fmt.Sprintf("%d:%02d", ms/60000, ms/1000%60) }

// drawNow draws the song playing's text, the times and the progress bar over Now Playing.
func (s *Sim) drawNow(img *image.RGBA, a *art) {
	fill(img, image.Rect(textX, textTop, screen.W, textBottom), white)
	fill(img, image.Rect(0, timeY0, barX0-1, timeY1), white)
	fill(img, image.Rect(barX1+1, timeY0, screen.W, timeY1), white)
	cur, ok := s.song()
	if !ok {
		drawText(img, textX, textTop+8, 2, grey, "Nothing")
		return
	}
	w := screen.W - textX - 6
	drawText(img, textX, textTop+6, 2, black, fitText(cur.Title, 2, w))
	drawText(img, textX, textTop+34, 2, black, fitText(cur.Artist, 2, w))
	drawText(img, textX, textTop+60, 2, grey, fitText(cur.Album, 2, w))
	state := "Paused"
	if s.status == "playing" {
		state = "Playing"
	}
	drawText(img, textX, textTop+88, 1, grey, fmt.Sprintf("%d of %d  %s  Vol %d", s.pos()+1, len(s.queue), state, s.volume))
	length, at := lengthOf(cur), min(s.elapsed(), lengthOf(cur))
	drawText(img, 8, timeY0+7, 2, black, clock(at))
	left := "-" + clock(length-at)
	drawText(img, screen.W-6-textWidth(left, 2), timeY0+7, 2, black, left)
	filled := barX0 + (barX1-barX0)*at/max(length, 1)
	for x := barX0; x < barX1; x++ {
		col := &a.barEmpty
		if x < filled {
			col = &a.barFull
		}
		for y := barY0; y < barY1; y++ {
			img.SetRGBA(x, y, col[y-barY0])
		}
	}
}

// simScreen is the simulator's screen as a mirror's source.
type simScreen struct {
	s   *Sim
	img *image.RGBA
}

// Screen is the simulator's screen, for the mirror.
func (s *Sim) Screen() screen.Source {
	return &simScreen{s: s, img: image.NewRGBA(image.Rect(0, 0, screen.W, screen.H))}
}

// Grab draws the screen; dark, it keeps its last frame, as the Q2's framebuffer does, and the
// state's screen=off tells the mirror.
func (v *simScreen) Grab(dst []uint16) error {
	v.s.mu.Lock()
	if v.s.screenOn(time.Now()) {
		v.s.render(v.img)
	}
	v.s.mu.Unlock()
	p := v.img.Pix
	for i := range dst {
		dst[i] = screen.RGB565(p[i*4], p[i*4+1], p[i*4+2])
	}
	return nil
}

func (v *simScreen) Close() error { return nil }
