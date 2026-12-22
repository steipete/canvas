package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStaticHandler_ServesIndex(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>root</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	h, err := NewStaticHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body=%q", resp.StatusCode, string(b))
	}
	if !strings.Contains(string(b), "root") {
		t.Fatalf("body missing content: %q", string(b))
	}
}

func TestStaticHandler_WelcomeWhenMissingRootIndex(t *testing.T) {
	dir := t.TempDir()
	h, err := NewStaticHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	h.SetWelcome(func() WelcomeData {
		return WelcomeData{ServeDir: dir, HTTPURL: "http://127.0.0.1:1/"}
	})

	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body=%q", resp.StatusCode, string(b))
	}
	if !strings.Contains(string(b), "Hello Canvas") && !strings.Contains(string(b), "Canvas") {
		t.Fatalf("expected welcome content: %q", string(b))
	}
}

func TestStaticHandler_ServesSubdirIndex(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "yolo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "yolo", "index.htm"), []byte("<p>yolo</p>"), 0o644); err != nil {
		t.Fatal(err)
	}

	h, err := NewStaticHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	for _, p := range []string{"/yolo", "/yolo/"} {
		resp, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("path=%q status=%d body=%q", p, resp.StatusCode, string(b))
		}
		if !strings.Contains(string(b), "yolo") {
			t.Fatalf("path=%q body missing content: %q", p, string(b))
		}
	}
}

func TestStaticHandler_DoesNotListDirectories(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "emptydir"), 0o755); err != nil {
		t.Fatal(err)
	}

	h, err := NewStaticHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/emptydir/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status=%d body=%q", resp.StatusCode, string(b))
	}
}

func TestStaticHandler_PreventsTraversalOutsideRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := NewStaticHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/../secrets")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status=%d body=%q", resp.StatusCode, string(b))
	}
}

func TestStaticHandler_SameSecondEdits(t *testing.T) {
	dir := t.TempDir()
	h, err := NewStaticHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	for url, file := range map[string]string{"/": "index.html", "/script.js": "script.js"} {
		path := filepath.Join(dir, file)
		stamp := time.Unix(1700000000, 0)
		for i, body := range []string{"first", "other"} {
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			mod := stamp.Add(time.Duration(i) * time.Millisecond)
			if err := os.Chtimes(path, mod, mod); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, url, nil)
			if i > 0 {
				req.Header.Set("If-Modified-Since", stamp.UTC().Format(http.TimeFormat))
			}
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK || rr.Body.String() != body || rr.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("%s: status %d, body %q, cache %q", url, rr.Code, rr.Body, rr.Header().Get("Cache-Control"))
			}
		}
	}
}
