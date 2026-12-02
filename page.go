// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"bytes"
	"compress/gzip"
	"embed"
	"fmt"
	"hash/fnv"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// webFiles is the page; its tests stay outside web/.
//
//go:embed all:web
var webFiles embed.FS

// pageFiles serves the page's files: each with an ETag and no-cache, so a page checks for a new
// version cheaply, and text gzipped once at start for a browser that takes it.
type pageFiles struct {
	files map[string]*pageFile // by path, "index.html" for /
	disk  http.Handler         // -web's folder instead, served as it is
	dir   string               // that folder
}

type pageFile struct {
	body, gz []byte
	ctype    string
	etag     string
}

// deckPage is Deck's own page, web/.
var deckPage, _ = fs.Sub(webFiles, "web")

// loadPage reads the page in sub, or the folder dir when it is given.
func loadPage(dir string, sub fs.FS) *pageFiles {
	if dir != "" {
		return &pageFiles{disk: http.FileServer(http.Dir(dir)), dir: dir}
	}
	p := &pageFiles{files: map[string]*pageFile{}}
	fs.WalkDir(sub, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, err := fs.ReadFile(sub, name)
		if err != nil {
			return nil
		}
		h := fnv.New64a()
		h.Write(b)
		f := &pageFile{body: b, ctype: contentType(name), etag: fmt.Sprintf(`"%x"`, h.Sum64())}
		if compressible(f.ctype) && len(b) > 512 {
			var z bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
			zw.Write(b)
			zw.Close()
			if z.Len() < len(b) {
				f.gz = z.Bytes()
			}
		}
		p.files[name] = f
		return nil
	})
	return p
}

func contentType(name string) string {
	switch path.Ext(name) {
	case ".webmanifest":
		return "application/manifest+json"
	case ".mjs", ".js":
		return "text/javascript; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	}
	if t := mime.TypeByExtension(path.Ext(name)); t != "" {
		return t
	}
	return "application/octet-stream"
}

func compressible(ctype string) bool {
	return strings.HasPrefix(ctype, "text/") || strings.Contains(ctype, "json") || strings.Contains(ctype, "svg")
}

// read is the file name's bytes, from -web's folder as it is now when there is one.
func (p *pageFiles) read(name string) ([]byte, bool) {
	if p.disk != nil {
		b, err := os.ReadFile(filepath.Join(p.dir, filepath.FromSlash(name)))
		return b, err == nil
	}
	f, ok := p.files[name]
	if !ok {
		return nil, false
	}
	return f.body, true
}

func (p *pageFiles) serve(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Cache-Control", "no-cache")
	if p.disk != nil {
		p.disk.ServeHTTP(rw, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" || strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	f, ok := p.files[name]
	if !ok {
		http.NotFound(rw, r)
		return
	}
	h := rw.Header()
	h.Set("Content-Type", f.ctype)
	h.Set("ETag", f.etag)
	h.Add("Vary", "Accept-Encoding")
	if match := r.Header.Get("If-None-Match"); match != "" && etagMatch(match, f.etag) {
		rw.WriteHeader(http.StatusNotModified)
		return
	}
	body := f.body
	if f.gz != nil && acceptsGzip(r) {
		h.Set("Content-Encoding", "gzip")
		body = f.gz
	}
	h.Set("Content-Length", fmt.Sprint(len(body)))
	rw.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		rw.Write(body)
	}
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		enc, q, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.TrimSpace(enc) == "gzip" && strings.TrimSpace(q) != "q=0" {
			return true
		}
	}
	return false
}

// etagMatch is whether an If-None-Match header names tag (or is *).
func etagMatch(header, tag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == tag || t == "*" {
			return true
		}
	}
	return false
}
