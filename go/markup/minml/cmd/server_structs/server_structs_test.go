package server_structs

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDiskTargetTempDirLifecycle(t *testing.T) {
	dt := NewDiskTarget("")
	if err := dt.Init(); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	root := dt.Root()
	if root == "" {
		t.Fatal("expected non-empty temp root")
	}

	if err := dt.WriteFile("sub/dir/page.html", []byte("<p>hi</p>")); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	got, err := fs.ReadFile(dt.FS(), "sub/dir/page.html")
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(got) != "<p>hi</p>" {
		t.Fatalf("ReadFile = %q, want %q", got, "<p>hi</p>")
	}
	if err := dt.RemoveFile("sub/dir/page.html"); err != nil {
		t.Fatalf("RemoveFile failed: %v", err)
	}
	if _, err := fs.Stat(dt.FS(), "sub/dir/page.html"); !os.IsNotExist(err) {
		t.Fatalf("expected file removed, stat err = %v", err)
	}

	if err := dt.Cleanup(); err != nil {
		t.Fatalf("Cleanup failed: %v", err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("expected temp root removed, stat err = %v", err)
	}
}

func TestDiskTargetRefusesExistingDirectory(t *testing.T) {
	existing := filepath.Join(t.TempDir(), "__build")
	if err := os.Mkdir(existing, 0755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(existing, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("precious"), 0644); err != nil {
		t.Fatal(err)
	}

	dt := NewDiskTarget(existing)
	if err := dt.Init(); err == nil {
		t.Fatal("expected Init to fail when directory already exists")
	}
	if err := dt.Cleanup(); err != nil {
		t.Fatalf("Cleanup returned error: %v", err)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("existing directory content was removed: %v", err)
	}
}

func TestMemoryTargetNestedPaths(t *testing.T) {
	mt := NewMemoryTarget()
	if err := mt.Init(); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	defer func() { _ = mt.Cleanup() }()

	if err := mt.WriteFile("a/b/index.html", []byte("<p>ok</p>")); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	got, err := fs.ReadFile(mt.FS(), "a/b/index.html")
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(got) != "<p>ok</p>" {
		t.Fatalf("ReadFile = %q, want %q", got, "<p>ok</p>")
	}
	if err := mt.RemoveFile("a/b/index.html"); err != nil {
		t.Fatalf("RemoveFile failed: %v", err)
	}
	if _, err := fs.Stat(mt.FS(), "a/b/index.html"); err == nil {
		t.Fatal("expected file removed from MemoryTarget")
	}
}

func TestSseClients(t *testing.T) {
	var clients SseClients
	c1 := clients.Add()
	c2 := clients.Add()

	clients.Notify("reload")
	// Second notify should not block even if channel buffers are full.
	clients.Notify("reload")

	if got := <-c1; got != "reload" {
		t.Fatalf("c1 got %q, want reload", got)
	}
	if got := <-c2; got != "reload" {
		t.Fatalf("c2 got %q, want reload", got)
	}

	clients.Remove(c1)
	clients.Notify("shutdown")

	if got := <-c2; got != "shutdown" {
		t.Fatalf("c2 got %q, want shutdown", got)
	}
	select {
	case ev := <-c1:
		t.Fatalf("removed client received unexpected event %q", ev)
	default:
	}
}

func TestLoggingHandlerAndFlusher(t *testing.T) {
	var flushed bool
	h := &LoggingHandler{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
				flushed = true
			}
		}),
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	if !flushed || !rec.Flushed {
		t.Fatal("expected StatusRecorder to forward Flush")
	}
}
