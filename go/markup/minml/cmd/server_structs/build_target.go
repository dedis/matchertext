package server_structs

import (
	"io/fs"
	"os"
	stdpath "path"
	"path/filepath"

	"github.com/spf13/afero"
)

// BuildTarget abstracts where the server stores converted build artifacts.
type BuildTarget interface {
	Init() error
	Cleanup() error

	FS() fs.FS
	WriteFile(path string, data []byte) error
	RemoveFile(path string) error
}

// DiskTarget stores build artifacts inside a directory on disk.
type DiskTarget struct {
	root    string
	created bool
}

// NewDiskTarget creates a disk-backed build target rooted at path.
// If path is empty, Init creates a unique temporary directory.
func NewDiskTarget(path string) *DiskTarget {
	return &DiskTarget{root: path}
}

// Root returns the directory path of the disk target.
func (d *DiskTarget) Root() string {
	return d.root
}

// Init creates the target root directory.
// If a non-empty root already exists, Init returns an error without modifying it.
func (d *DiskTarget) Init() error {
	if d.root == "" {
		dir, err := os.MkdirTemp("", "minml-build-*")
		if err != nil {
			return err
		}
		d.root = dir
		d.created = true
		return nil
	}
	if parent := filepath.Dir(d.root); parent != "." && parent != d.root {
		if err := os.MkdirAll(parent, 0755); err != nil {
			return err
		}
	}
	if err := os.Mkdir(d.root, 0755); err != nil {
		return err
	}
	d.created = true
	return nil
}

// Cleanup removes the directory created by Init.
func (d *DiskTarget) Cleanup() error {
	if !d.created || d.root == "" {
		return nil
	}
	err := os.RemoveAll(d.root)
	d.created = false
	return err
}

// FS returns a read-only filesystem view rooted at the disk target.
func (d *DiskTarget) FS() fs.FS {
	return os.DirFS(d.root)
}

// WriteFile writes data to a slash-separated relative file path in the disk target.
func (d *DiskTarget) WriteFile(path string, data []byte) error {
	full := filepath.Join(d.root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0644)
}

// RemoveFile deletes a slash-separated relative file path from the disk target.
func (d *DiskTarget) RemoveFile(path string) error {
	return os.Remove(filepath.Join(d.root, filepath.FromSlash(path)))
}

// MemoryTarget stores build artifacts in an in-memory filesystem.
type MemoryTarget struct {
	fs afero.Fs
}

// NewMemoryTarget creates an in-memory build target.
func NewMemoryTarget() *MemoryTarget {
	return &MemoryTarget{fs: afero.NewMemMapFs()}
}

// Init is a no-op for the in-memory target.
func (m *MemoryTarget) Init() error { return nil }

// Cleanup is a no-op for the in-memory target.
func (m *MemoryTarget) Cleanup() error { return nil }

// FS returns a filesystem view of the in-memory target.
func (m *MemoryTarget) FS() fs.FS {
	return afero.NewIOFS(m.fs)
}

// WriteFile writes data to a slash-separated relative file path in memory.
func (m *MemoryTarget) WriteFile(path string, data []byte) error {
	if dir := stdpath.Dir(path); dir != "." && dir != "/" {
		if err := m.fs.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	return afero.WriteFile(m.fs, path, data, 0644)
}

// RemoveFile deletes a slash-separated relative file path from memory.
func (m *MemoryTarget) RemoveFile(path string) error {
	return m.fs.Remove(path)
}
