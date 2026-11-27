// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package art

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFit(t *testing.T) {
	for _, tc := range [][5]int{{1000, 1000, 96, 96, 96}, {1200, 600, 192, 192, 96}, {300, 900, 384, 128, 384},
		{50, 40, 768, 50, 40}, {5000, 2, 96, 96, 1}} {
		if w, h := fit(tc[0], tc[1], tc[2]); w != tc[3] || h != tc[4] {
			t.Errorf("%v: %d×%d", tc, w, h)
		}
	}
}

// A picture half red, half blue (left, right) scales to the same halves, each pixel the mean of its box.
func TestScale(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			c := color.NRGBA{200, 0, 0, 255}
			if x >= 20 {
				c = color.NRGBA{0, 0, 100, 255}
			}
			src.Set(x, y, c)
		}
	}
	out := scale(src, 4, 2)
	if out.Bounds().Dx() != 4 || out.Bounds().Dy() != 2 {
		t.Fatal(out.Bounds())
	}
	if c := out.RGBAAt(0, 1); c != (color.RGBA{200, 0, 0, 255}) {
		t.Fatal(c)
	}
	if c := out.RGBAAt(3, 0); c != (color.RGBA{0, 0, 100, 255}) {
		t.Fatal(c)
	}
	// A YCbCr picture (a decoded JPEG) reads too.
	var b bytes.Buffer
	jpeg.Encode(&b, src, &jpeg.Options{Quality: 100})
	img, _ := jpeg.Decode(&b)
	if c := scale(img, 2, 1).RGBAAt(0, 0); c.R < 180 || c.B > 30 {
		t.Fatal(c)
	}
}

func pngOf(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

func TestThumbnail(t *testing.T) {
	out, err := Thumbnail(pngOf(600, 300), "image/png", 192)
	if err != nil {
		t.Fatal(err)
	}
	if cfg, f, err := image.DecodeConfig(bytes.NewReader(out)); err != nil || f != "jpeg" || cfg.Width != 192 || cfg.Height != 96 {
		t.Fatalf("%+v %s %v", cfg, f, err)
	}
	// A JPEG that already fits is itself; a PNG that fits is made a JPEG.
	var j bytes.Buffer
	jpeg.Encode(&j, image.NewGray(image.Rect(0, 0, 50, 50)), nil)
	if out, _ := Thumbnail(j.Bytes(), "image/jpeg", 96); !bytes.Equal(out, j.Bytes()) {
		t.Fatal("JPEG made again")
	}
	if out, _ := Thumbnail(pngOf(50, 50), "image/png", 96); mimeOf(out) != "image/jpeg" {
		t.Fatal("PNG kept")
	}
	if _, err := Thumbnail([]byte("not a picture"), "", 96); err == nil {
		t.Fatal("nonsense scaled")
	}
}

func TestCache(t *testing.T) {
	dir := t.TempDir()
	src := Source{File: filepath.Join(dir, "cover.png")}
	os.WriteFile(src.File, pngOf(400, 400), 0o644)
	c := NewCache(filepath.Join(dir, "art"))
	stop := make(chan struct{})
	defer close(stop)
	go c.Run(stop)
	p, err := c.Thumb("a1", src, 96, 5*time.Second)
	if err != nil || filepath.Base(p) != "a1-96.jpg" {
		t.Fatal(p, err)
	}
	info, _ := os.Stat(p)
	// Asked again, it is there; a newer source makes a new one.
	if p2, err := c.Thumb("a1", src, 96, 0); err != nil || p2 != p {
		t.Fatal(p2, err)
	}
	later := time.Now().Add(time.Hour)
	os.WriteFile(src.File, pngOf(200, 100), 0o644)
	os.Chtimes(src.File, later, later)
	p, _ = c.Thumb("a1", src, 96, 5*time.Second)
	if info2, _ := os.Stat(p); info2.ModTime().Equal(info.ModTime()) {
		t.Fatal("stale thumbnail kept")
	}
	b, _ := os.ReadFile(p)
	if cfg, _, _ := image.DecodeConfig(bytes.NewReader(b)); cfg.Width != 96 || cfg.Height != 48 {
		t.Fatal(cfg)
	}
	e1, _ := src.ETag(96)
	e2, _ := src.ETag(192)
	if e1 == e2 || e1 == "" {
		t.Fatal("etags")
	}
	if _, err := c.Thumb("x", Source{File: filepath.Join(dir, "none.jpg")}, 96, time.Second); err != ErrNone {
		t.Fatal(err)
	}
}
