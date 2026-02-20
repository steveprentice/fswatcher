package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToDisplayPathSingleRoot(t *testing.T) {
	root := filepath.Clean("/tmp/work")
	path := filepath.Join(root, "a", "b.txt")

	got := toDisplayPath(root, path)
	if got != "a/b.txt" {
		t.Fatalf("expected relative path, got %q", got)
	}
}

func TestDisplayPathMultiRoot(t *testing.T) {
	root := filepath.Clean("/tmp/work")
	path := filepath.Join(root, "main.go")

	got := displayPath(root, path, true)
	expected := "[/tmp/work] main.go"
	if got != expected {
		t.Fatalf("expected %q, got %q", expected, got)
	}
}

func TestResolveRootsDedupes(t *testing.T) {
	tmp := t.TempDir()
	a := filepath.Join(tmp, "a")
	b := filepath.Join(tmp, "b")
	if err := os.MkdirAll(a, 0o755); err != nil {
		t.Fatalf("mkdir a: %v", err)
	}
	if err := os.MkdirAll(b, 0o755); err != nil {
		t.Fatalf("mkdir b: %v", err)
	}

	roots, err := resolveRoots([]string{a, b, a})
	if err != nil {
		t.Fatalf("resolve roots: %v", err)
	}
	if len(roots) != 2 {
		t.Fatalf("expected 2 deduped roots, got %d", len(roots))
	}
}

func TestResolveRootsFailsForFile(t *testing.T) {
	tmp := t.TempDir()
	file := filepath.Join(tmp, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	_, err := resolveRoots([]string{file})
	if err == nil {
		t.Fatalf("expected error for non-directory path")
	}
}
