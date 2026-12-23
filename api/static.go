package main

import (
	"compress/gzip"
	"net/http"
	"path"
	"strings"
)

// staticFiles serves the exported web app. Files under /_next/static/ carry a
// content hash in their name, so browsers may keep them; everything else is
// revalidated so an upgrade shows at once. Text files are sent compressed.
// API responses never pass through here.
func staticFiles(root string) http.Handler {
	files := http.FileServer(http.Dir(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/_next/static/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if !compressible(r) {
			files.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "Accept-Encoding")
		z := &gzipResponse{ResponseWriter: w}
		defer z.close()
		files.ServeHTTP(z, r)
	})
}

func compressible(r *http.Request) bool {
	if r.Method != http.MethodGet || r.Header.Get("Range") != "" || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		return false
	}
	switch path.Ext(r.URL.Path) {
	case "", ".html", ".js", ".css", ".json", ".svg", ".txt":
		return true
	}
	return false
}

// gzipResponse compresses successful responses only; redirects, 304 and errors
// pass through unchanged.
type gzipResponse struct {
	http.ResponseWriter
	writer  *gzip.Writer
	started bool
}

func (z *gzipResponse) WriteHeader(status int) {
	if !z.started {
		z.started = true
		if status == http.StatusOK {
			z.Header().Del("Content-Length")
			z.Header().Set("Content-Encoding", "gzip")
			z.writer = gzip.NewWriter(z.ResponseWriter)
		}
	}
	z.ResponseWriter.WriteHeader(status)
}

func (z *gzipResponse) Write(p []byte) (int, error) {
	if !z.started {
		if z.Header().Get("Content-Type") == "" {
			z.Header().Set("Content-Type", http.DetectContentType(p))
		}
		z.WriteHeader(http.StatusOK)
	}
	if z.writer != nil {
		return z.writer.Write(p)
	}
	return z.ResponseWriter.Write(p)
}

func (z *gzipResponse) close() {
	if z.writer != nil {
		_ = z.writer.Close()
	}
}
