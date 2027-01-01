package importer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func archive(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestDownloadSkipsUnchangedFile(t *testing.T) {
	sent := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != userAgent {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		sent++
		w.Write([]byte("data"))
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "dump.tgz")

	for range 2 {
		if err := Download(context.Background(), srv.Client(), srv.URL, dest); err != nil {
			t.Fatal(err)
		}
	}
	if sent != 1 {
		t.Errorf("file sent %d times, want 1", sent)
	}
	if b, _ := os.ReadFile(dest); string(b) != "data" {
		t.Errorf("content = %q", b)
	}
}

func TestDownloadKeepsOldFileOnError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "dump.tgz")
	os.WriteFile(dest, []byte("old"), 0o600)

	if err := Download(context.Background(), srv.Client(), srv.URL, dest); err == nil {
		t.Fatal("want error for 404")
	}
	if b, _ := os.ReadFile(dest); string(b) != "old" {
		t.Errorf("content = %q", b)
	}
}

func TestExtract(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.tgz")
	dest := filepath.Join(dir, "dump.db")
	os.WriteFile(src, archive(t, "./"+dumpName, "contents"), 0o600)

	if err := Extract(src, dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "contents" {
		t.Errorf("content = %q", b)
	}
}

func TestExtractRejectsBadArchives(t *testing.T) {
	whole := archive(t, dumpName, "contents")
	cases := map[string][]byte{
		"missing dump": archive(t, "other.txt", "x"),
		"truncated":    whole[:len(whole)-6],
		"not gzip":     []byte("nope"),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "a.tgz")
			dest := filepath.Join(dir, "dump.db")
			os.WriteFile(src, data, 0o600)

			if err := Extract(src, dest); err == nil {
				t.Fatal("want error")
			}
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Error("partial dump was left in place")
			}
		})
	}
}
