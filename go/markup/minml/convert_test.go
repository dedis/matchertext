package minml

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConvertSingleFileAnyExtension(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "snippet.txt")
	if err := os.WriteFile(path, []byte("p[hello]"), 0644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := Convert(path, &buf, true, []string{"minml", "m"}); err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	if got, want := buf.String(), "<p>hello</p>"; got != want {
		t.Fatalf("Convert output = %q, want %q", got, want)
	}
}

func TestConvertDirectoryFiltersAndWritesHeadersToWriter(t *testing.T) {
	dir := t.TempDir()
	mFile := filepath.Join(dir, "page.m")
	txtFile := filepath.Join(dir, "notes.txt")
	subDir := filepath.Join(dir, "sub")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}
	xmlFile := filepath.Join(subDir, "data.minml")

	if err := os.WriteFile(mFile, []byte("p[hi]"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtFile, []byte("not minml ["), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(xmlFile, []byte("![xml]root[ok]"), 0644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := Convert(dir, &buf, true, []string{"minml", "m"}); err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}

	out := buf.String()
	if strings.Contains(out, "notes.txt") {
		t.Fatalf("skipped file header leaked into output: %q", out)
	}
	if !strings.Contains(out, "\n"+mFile+": \n<p>hi</p>") {
		t.Fatalf("missing converted page.m output in %q", out)
	}
	if !strings.Contains(out, "\n"+xmlFile+": \n<?xml version=\"1.0\" encoding=\"UTF-8\"?><root>ok</root>") {
		t.Fatalf("missing converted xml output in %q", out)
	}
}

func TestConvertMissingPathReturnsError(t *testing.T) {
	var buf bytes.Buffer
	err := Convert(filepath.Join(t.TempDir(), "does-not-exist.m"), &buf, false, []string{"m"})
	if err == nil {
		t.Fatal("expected error for missing path, got nil")
	}
	if !os.IsNotExist(err) {
		t.Fatalf("expected os.IsNotExist error, got %v", err)
	}
}

func TestConvertReaderAndString(t *testing.T) {
	var buf bytes.Buffer
	if err := ConvertReader(strings.NewReader("![html]p[hi]"), &buf, "stdin"); err != nil {
		t.Fatalf("ConvertReader error: %v", err)
	}
	if got, want := buf.String(), "<!DOCTYPE html><p>hi</p>"; got != want {
		t.Fatalf("ConvertReader = %q, want %q", got, want)
	}

	if _, err := ConvertString("p[unclosed"); err == nil {
		t.Fatal("expected error for invalid MinML")
	}
}

func TestIsMinmlFileAndIsXMLDocument(t *testing.T) {
	ok, ext := IsMinmlFile("dir/file.minml", []string{"minml", "m"})
	if !ok || ext != "minml" {
		t.Fatalf("IsMinmlFile = (%v, %q), want (true, %q)", ok, ext, "minml")
	}
	ok, ext = IsMinmlFile("dir/noext", []string{"minml", "m"})
	if ok || ext != "" {
		t.Fatalf("IsMinmlFile(noext) = (%v, %q), want (false, %q)", ok, ext, "")
	}
	if !IsXMLDocument([]byte("![xml]root[]")) {
		t.Fatal("expected IsXMLDocument to be true")
	}
	if IsXMLDocument([]byte("![html]p[]")) {
		t.Fatal("expected IsXMLDocument to be false")
	}
}
