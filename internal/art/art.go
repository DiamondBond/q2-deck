// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package art serves pictures: a folder's picture file or a song's embedded one, as it is or as a
// JPEG thumbnail 96, 192, 384 or 768 px square at most. Thumbnails are made by one worker, one at a
// time (decoding is the Q2's heaviest work), and kept on the card for the next time.
package art

import (
	"bytes"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/jpeg"
	_ "image/png" // decoded too
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/DiamondBond/q2-deck/internal/q2"
	"github.com/DiamondBond/q2-deck/internal/tags"
)

// Sizes are the thumbnails' sizes.
var Sizes = []int{96, 192, 384, 768}

const (
	maxPixels   = 40 << 20 // a picture larger than this (40 MP) isn't decoded
	maxOriginal = 32 << 20 // nor read
	quality     = 82
)

var (
	ErrNone    = errors.New("art: no picture")
	ErrBusy    = errors.New("art: the thumbnail isn't ready yet")
	ErrTooBig  = errors.New("art: the picture is too large to scale")
	errNoCache = errors.New("art: the cache folder isn't there")
)

// Source is where a picture is: a picture file, or else a song's embedded picture (local paths).
type Source struct {
	File string
	Song string
}

func (s Source) path() string {
	if s.File != "" {
		return s.File
	}
	return s.Song
}

// Stamp is the source file's modification time and size, which change when the picture may have.
func (s Source) Stamp() (time.Time, int64, error) {
	info, err := os.Stat(s.path())
	if err != nil {
		return time.Time{}, 0, err
	}
	return info.ModTime(), info.Size(), nil
}

// ETag names the picture at size (0 the original) as the source now is.
func (s Source) ETag(size int) (string, error) {
	mt, n, err := s.Stamp()
	if err != nil {
		return "", err
	}
	h := fnv.New64a()
	fmt.Fprintf(h, "%s\x00%d\x00%d\x00%d", s.path(), mt.UnixNano(), n, size)
	return fmt.Sprintf(`"%x"`, h.Sum64()), nil
}

// Original is the picture's bytes and type, as on the card.
func Original(s Source) ([]byte, string, error) {
	if s.File != "" {
		f, err := os.Open(s.File)
		if err != nil {
			return nil, "", err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, maxOriginal+1))
		if err != nil {
			return nil, "", err
		}
		if len(b) > maxOriginal {
			return nil, "", ErrTooBig
		}
		return b, mimeOf(b), nil
	}
	p, err := tags.ReadPicture(s.Song)
	if err != nil {
		return nil, "", err
	}
	if p == nil {
		return nil, "", ErrNone
	}
	return p.Data, mimeOf(p.Data), nil
}

func mimeOf(b []byte) string {
	switch {
	case len(b) > 3 && b[0] == 0xFF && b[1] == 0xD8:
		return "image/jpeg"
	case len(b) > 8 && string(b[1:4]) == "PNG":
		return "image/png"
	}
	return "application/octet-stream"
}

// Cache makes thumbnails into Dir, <name>-<size>.jpg, each stamped with its source's modification
// time, so a changed source makes a new one.
type Cache struct {
	Dir string

	jobs chan *job
	mu   sync.Mutex
	busy map[string]*job // by thumbnail path, queued or being made
}

type job struct {
	path string
	src  Source
	size int
	done chan struct{}
	err  error
}

func NewCache(dir string) *Cache {
	return &Cache{Dir: dir, jobs: make(chan *job, 64), busy: map[string]*job{}}
}

// Run makes the thumbnails asked for, one at a time, until stop closes.
func (c *Cache) Run(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case j := <-c.jobs:
			j.err = c.make(j)
			c.mu.Lock()
			delete(c.busy, j.path)
			c.mu.Unlock()
			close(j.done)
		}
	}
}

// Thumb is the path of name's thumbnail at size, made from src if it isn't there or is stale. It
// waits up to wait for one to be made, then gives ErrBusy (it is still made, for the next ask).
func (c *Cache) Thumb(name string, src Source, size int, wait time.Duration) (string, error) {
	mt, _, err := src.Stamp()
	if err != nil {
		return "", ErrNone
	}
	path := filepath.Join(c.Dir, fmt.Sprintf("%s-%d.jpg", name, size))
	if info, err := os.Stat(path); err == nil && info.ModTime().Equal(mt) {
		return path, nil
	}
	c.mu.Lock()
	j, ok := c.busy[path]
	if !ok {
		j = &job{path: path, src: src, size: size, done: make(chan struct{})}
		select {
		case c.jobs <- j:
			c.busy[path] = j
		default:
			c.mu.Unlock()
			return "", ErrBusy // too many waiting: the original serves this time
		}
	}
	c.mu.Unlock()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-j.done:
		if j.err != nil {
			return "", j.err
		}
		return path, nil
	case <-t.C:
		return "", ErrBusy
	}
}

// make decodes the source, scales it and writes the thumbnail, stamped with the source's time.
func (c *Cache) make(j *job) error {
	if err := os.Mkdir(c.Dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return errNoCache // the app's folder is gone: the card is away
	}
	mt, _, err := j.src.Stamp()
	if err != nil {
		return ErrNone
	}
	b, mime, err := Original(j.src)
	if err != nil {
		return err
	}
	out, err := Thumbnail(b, mime, j.size)
	if err != nil {
		return err
	}
	if err := q2.WriteFile(j.path, out); err != nil {
		return err
	}
	return os.Chtimes(j.path, mt, mt)
}

// Thumbnail is picture b as a JPEG that fits in size×size: b itself when it is a JPEG that fits.
func Thumbnail(b []byte, mime string, size int) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, ErrTooBig
	}
	w, h := fit(cfg.Width, cfg.Height, size)
	if w == cfg.Width && h == cfg.Height && mime == "image/jpeg" {
		return b, nil
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, scale(img, w, h), &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
