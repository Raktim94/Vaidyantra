package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "_next", "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("const value = 1;\n", 200)
	if err := os.WriteFile(filepath.Join(root, "_next", "static", "a.js"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	get := func(target, encoding string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		r.Header.Set("Accept-Encoding", encoding)
		w := httptest.NewRecorder()
		staticFiles(root).ServeHTTP(w, r)
		return w
	}

	packed := get("/_next/static/a.js", "gzip, br")
	if packed.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(packed.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("hashed script headers: %v", packed.Header())
	}
	reader, err := gzip.NewReader(packed.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(reader); err != nil || string(got) != body {
		t.Fatalf("compressed body differs: %v", err)
	}
	if plain := get("/_next/static/a.js", ""); plain.Header().Get("Content-Encoding") != "" || plain.Body.String() != body {
		t.Fatal("a client without gzip must get the file as is")
	}
	missing := get("/nothing.js", "gzip")
	if missing.Code != http.StatusNotFound || missing.Header().Get("Content-Encoding") != "" {
		t.Fatalf("missing file: %d %v", missing.Code, missing.Header())
	}
}
