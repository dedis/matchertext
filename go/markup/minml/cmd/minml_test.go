package main

import (
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dedis/matchertext/go/markup/minml/cmd/server_structs"
	"github.com/fsnotify/fsnotify"
)

func TestRunHelpAndNoArgs(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"minml"}, strings.NewReader(""), &out, &errBuf); code != 1 {
		t.Fatalf("no args exit code = %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "USAGE:") {
		t.Fatalf("expected usage on stderr, got %q", errBuf.String())
	}

	for _, argv := range [][]string{
		{"minml", "help"},
		{"minml", "-h"},
		{"minml", "--help"},
		{"minml", "convert", "--help"},
		{"minml", "from-xml", "-h"},
		{"minml", "server", "--help"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := run(argv, strings.NewReader(""), &out, &errBuf); code != 0 {
			t.Fatalf("%v exit code = %d, want 0 (stderr: %s)", argv, code, errBuf.String())
		}
		if !strings.Contains(errBuf.String(), "USAGE:") {
			t.Fatalf("%v missing USAGE in stderr: %q", argv, errBuf.String())
		}
	}
}

func TestRunConvertFileAndStdin(t *testing.T) {
	dir := t.TempDir()
	txtPath := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(txtPath, []byte("p[hello]"), 0644); err != nil {
		t.Fatal(err)
	}

	// Single file with non-.m extension converts cleanly.
	var out, errBuf bytes.Buffer
	if code := run([]string{"minml", txtPath}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, errBuf.String())
	}
	if out.String() != "<p>hello</p>" {
		t.Fatalf("stdout = %q, want %q", out.String(), "<p>hello</p>")
	}

	// Stdin via '-' (implicit and explicit convert).
	for _, argv := range [][]string{{"minml", "-"}, {"minml", "convert", "-"}} {
		out.Reset()
		errBuf.Reset()
		if code := run(argv, strings.NewReader("![xml]root[ok]"), &out, &errBuf); code != 0 {
			t.Fatalf("%v exit code = %d, stderr = %s", argv, code, errBuf.String())
		}
		want := `<?xml version="1.0" encoding="UTF-8"?><root>ok</root>`
		if out.String() != want {
			t.Fatalf("%v stdout = %q, want %q", argv, out.String(), want)
		}
	}

	// Flags before input path and --extensions=.txt normalization.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"minml", "convert", "--extensions=.txt", dir}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("convert dir exit code = %d, stderr = %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "<p>hello</p>") {
		t.Fatalf("expected converted txt file in directory output, got %q", out.String())
	}
}

func TestRunFromXML(t *testing.T) {
	dir := t.TempDir()
	xmlPath := filepath.Join(dir, "sample.xml")
	if err := os.WriteFile(xmlPath, []byte(`<root>hello</root>`), 0644); err != nil {
		t.Fatal(err)
	}

	// Default output file <input>.m.
	var out, errBuf bytes.Buffer
	if code := run([]string{"minml", "from-xml", xmlPath}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("from-xml exit code = %d, stderr = %s", code, errBuf.String())
	}
	mPath := filepath.Join(dir, "sample.m")
	data, err := os.ReadFile(mPath)
	if err != nil {
		t.Fatalf("reading output %s: %v", mPath, err)
	}
	if string(data) != "![xml]root[hello]" {
		t.Fatalf("sample.m = %q, want %q", string(data), "![xml]root[hello]")
	}

	// --output before input and writing to stdout via '-'.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"minml", "from-xml", "--output", "-", xmlPath}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("from-xml --output - exit code = %d, stderr = %s", code, errBuf.String())
	}
	if out.String() != "![xml]root[hello]" {
		t.Fatalf("stdout = %q, want %q", out.String(), "![xml]root[hello]")
	}

	// Stdin '-' defaults to stdout.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"minml", "from-xml", "-"}, strings.NewReader(`<a/>`), &out, &errBuf); code != 0 {
		t.Fatalf("from-xml - exit code = %d, stderr = %s", code, errBuf.String())
	}
	if out.String() != "![xml]a[]" {
		t.Fatalf("stdout = %q, want %q", out.String(), "![xml]a[]")
	}
}

func TestParseArgsOrderAndErrors(t *testing.T) {
	dir := t.TempDir()
	dashFile := filepath.Join(dir, "-weird.m")
	if err := os.WriteFile(dashFile, []byte("p[ok]"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := parseArgs([]string{"server", "--port", "9090", "--no-open", "--disk", "--extensions=txt,.foo", dir})
	if err != nil {
		t.Fatalf("parseArgs server failed: %v", err)
	}
	if cfg.command != CmdServer || cfg.port != "9090" || !cfg.noOpen || !cfg.diskBuild || cfg.inputPath != dir {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
	if !slices.Equal(cfg.extensions, []string{"minml", "m", "txt", "foo"}) {
		t.Fatalf("extensions = %v, want [minml m txt foo]", cfg.extensions)
	}

	// -- stops flag parsing so dash-prefixed filenames work.
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	cfg, err = parseArgs([]string{"convert", "--", "-weird.m"})
	if err != nil {
		t.Fatalf("parseArgs -- -weird.m failed: %v", err)
	}
	if cfg.inputPath != "-weird.m" {
		t.Fatalf("inputPath = %q, want -weird.m", cfg.inputPath)
	}

	errorCases := [][]string{
		{"convert"},
		{"convert", "--extensions"},
		{"convert", "--unknown", dir},
		{"convert", dir, dashFile},
		{"from-xml", "--output"},
		{"server", "-"},
		{"server", "--port"},
		{"server", "--disk=true", dir},
		{filepath.Join(dir, "missing.m")},
	}
	for _, tc := range errorCases {
		if _, err := parseArgs(tc); err == nil {
			t.Errorf("parseArgs(%v) expected error, got nil", tc)
		}
	}
}

func TestHandleWatchBatchSubdirectoriesAndSingleFile(t *testing.T) {
	root := t.TempDir()
	subDir := filepath.Join(root, "sub")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}
	pagePath := filepath.Join(subDir, "page.m")
	cssPath := filepath.Join(subDir, "page.css")
	if err := os.WriteFile(pagePath, []byte("p[v1]"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cssPath, []byte("body{}"), 0644); err != nil {
		t.Fatal(err)
	}

	target := server_structs.NewMemoryTarget()
	exts := []string{"minml", "m"}

	// Directory mode: editing nested file writes to sub/page.html, not root page.html.
	rebuilt := handleWatchBatch(map[string]fsnotify.Op{
		pagePath: fsnotify.Write,
		cssPath:  fsnotify.Write,
	}, root, "", target, exts)
	if !rebuilt {
		t.Fatal("expected rebuilt=true")
	}
	got, err := fs.ReadFile(target.FS(), "sub/page.html")
	if err != nil {
		t.Fatalf("expected sub/page.html, err: %v", err)
	}
	if !strings.HasPrefix(string(got), "<p>v1</p>") || !strings.Contains(string(got), "/___reload") {
		t.Fatalf("unexpected sub/page.html content: %q", string(got))
	}
	if _, err := fs.Stat(target.FS(), "page.html"); err == nil {
		t.Fatal("page.html should not be written at root")
	}

	// Removing sibling non-MinML file must NOT remove sub/page.html.
	if err := os.Remove(cssPath); err != nil {
		t.Fatal(err)
	}
	handleWatchBatch(map[string]fsnotify.Op{cssPath: fsnotify.Remove}, root, "", target, exts)
	if _, err := fs.Stat(target.FS(), "sub/page.css"); err == nil {
		t.Fatal("expected sub/page.css removed")
	}
	if _, err := fs.Stat(target.FS(), "sub/page.html"); err != nil {
		t.Fatalf("sub/page.html should still exist after deleting sub/page.css: %v", err)
	}

	// Atomic save (Rename event while file still exists on disk) rebuilds instead of removing.
	if err := os.WriteFile(pagePath, []byte("p[v2]"), 0644); err != nil {
		t.Fatal(err)
	}
	handleWatchBatch(map[string]fsnotify.Op{pagePath: fsnotify.Rename}, root, "", target, exts)
	got, err = fs.ReadFile(target.FS(), "sub/page.html")
	if err != nil || !strings.HasPrefix(string(got), "<p>v2</p>") {
		t.Fatalf("expected sub/page.html updated to v2, got %q (err=%v)", string(got), err)
	}

	// Removing nested MinML file removes sub/page.html.
	if err := os.Remove(pagePath); err != nil {
		t.Fatal(err)
	}
	handleWatchBatch(map[string]fsnotify.Op{pagePath: fsnotify.Remove}, root, "", target, exts)
	if _, err := fs.Stat(target.FS(), "sub/page.html"); err == nil {
		t.Fatal("expected sub/page.html removed")
	}

	// Single-file mode: sibling file changes in parent dir are ignored.
	singleTarget := server_structs.NewMemoryTarget()
	served := filepath.Join(root, "only.m")
	sibling := filepath.Join(root, "other.m")
	if err := os.WriteFile(served, []byte("p[served]"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sibling, []byte("p[other]"), 0644); err != nil {
		t.Fatal(err)
	}

	if rebuilt := handleWatchBatch(map[string]fsnotify.Op{sibling: fsnotify.Write}, root, served, singleTarget, exts); rebuilt {
		t.Fatal("single-file mode should ignore sibling file events")
	}
	if _, err := fs.Stat(singleTarget.FS(), "other.html"); err == nil {
		t.Fatal("sibling file should not be copied in single-file mode")
	}

	if rebuilt := handleWatchBatch(map[string]fsnotify.Op{served: fsnotify.Write}, root, served, singleTarget, exts); !rebuilt {
		t.Fatal("single-file mode should rebuild served file")
	}
	if _, err := fs.Stat(singleTarget.FS(), "only.html"); err != nil {
		t.Fatalf("expected only.html in single-file mode: %v", err)
	}
}

func TestServerHandlerFilesAndSSE(t *testing.T) {
	target := server_structs.NewMemoryTarget()
	if err := target.WriteFile("sub/page.m", []byte("p[ok]")); err != nil {
		t.Fatal(err)
	}
	if err := target.WriteFile("sub/data.m", []byte("![xml]root[1]")); err != nil {
		t.Fatal(err)
	}
	exts := []string{"minml", "m"}
	if err := convertFile(target, "sub/page.m", exts); err != nil {
		t.Fatal(err)
	}
	if err := convertFile(target, "sub/data.m", exts); err != nil {
		t.Fatal(err)
	}

	clients := &server_structs.SseClients{}
	handler := newServerHandler(target, clients)

	// HTML served with reload script.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub/page.html", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<p>ok</p>") || !strings.Contains(rec.Body.String(), "/___reload") {
		t.Fatalf("unexpected HTML response: %d %q", rec.Code, rec.Body.String())
	}

	// XML served without reload script.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub/data.xml", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "<script>") || !strings.Contains(rec.Body.String(), "<root>1</root>") {
		t.Fatalf("unexpected XML response: %d %q", rec.Code, rec.Body.String())
	}

	// SSE endpoint delivers reload event.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/___reload", nil).WithContext(ctx)
	sseRec := &syncRecorder{header: make(http.Header)}
	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(sseRec, req)
		close(done)
	}()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		clients.Notify("reload")
		if strings.Contains(sseRec.bodyString(), "event: reload") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done

	if got := sseRec.bodyString(); !strings.Contains(got, "event: reload\ndata: ok\n\n") {
		t.Fatalf("expected SSE reload event, got %q", got)
	}
}

type syncRecorder struct {
	mu     sync.Mutex
	header http.Header
	buf    bytes.Buffer
	status int
}

func (s *syncRecorder) Header() http.Header { return s.header }

func (s *syncRecorder) WriteHeader(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = code
}

func (s *syncRecorder) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncRecorder) Flush() {}

func (s *syncRecorder) bodyString() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}
