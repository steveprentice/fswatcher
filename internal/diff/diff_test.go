package diff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"

	"fswatcher/internal/model"
)

func TestEnrichFullFileThenSnapshotDiff(t *testing.T) {
	tempDir := t.TempDir()
	path := filepath.Join(tempDir, "note.txt")

	if err := os.WriteFile(path, []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	engine, err := NewEngine(Config{
		Root:         tempDir,
		ShowDiff:     true,
		MaxDiffBytes: 1024,
		MaxFileBytes: 1024,
		DetectGit:    false,
	})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}

	createEvent := model.Event{
		Timestamp: time.Now(),
		Event:     model.EventCreate,
		Path:      "note.txt",
		AbsPath:   path,
		Mode:      model.ModeCurated,
		OpBits:    uint32(fsnotify.Create),
	}
	engine.Enrich(&createEvent)

	if createEvent.GitStatus != "not_git" {
		t.Fatalf("expected git status not_git, got %q", createEvent.GitStatus)
	}
	if createEvent.Diff == nil {
		t.Fatalf("expected diff for create")
	}
	if createEvent.Diff.Kind != model.DiffKindFullFile {
		t.Fatalf("expected diff kind %s, got %s", model.DiffKindFullFile, createEvent.Diff.Kind)
	}
	if !strings.Contains(createEvent.Diff.Text, "hello") {
		t.Fatalf("expected full file text to include content")
	}

	if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	writeEvent := model.Event{
		Timestamp: time.Now(),
		Event:     model.EventWrite,
		Path:      "note.txt",
		AbsPath:   path,
		Mode:      model.ModeCurated,
		OpBits:    uint32(fsnotify.Write),
	}
	engine.Enrich(&writeEvent)

	if writeEvent.Diff == nil {
		t.Fatalf("expected diff for write")
	}
	if writeEvent.Diff.Kind != model.DiffKindSnapshot {
		t.Fatalf("expected diff kind %s, got %s", model.DiffKindSnapshot, writeEvent.Diff.Kind)
	}
	if !strings.Contains(writeEvent.Diff.Text, "-hello") && !strings.Contains(writeEvent.Diff.Text, "+hello world") {
		t.Fatalf("expected snapshot diff text to include content changes")
	}
}

func TestEnrichSkipsBinary(t *testing.T) {
	tempDir := t.TempDir()
	path := filepath.Join(tempDir, "blob.bin")

	if err := os.WriteFile(path, []byte{0x00, 0x01, 0x02}, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	engine, err := NewEngine(Config{
		Root:         tempDir,
		ShowDiff:     true,
		MaxDiffBytes: 1024,
		MaxFileBytes: 1024,
		DetectGit:    false,
	})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}

	ev := model.Event{
		Timestamp: time.Now(),
		Event:     model.EventCreate,
		Path:      "blob.bin",
		AbsPath:   path,
		Mode:      model.ModeCurated,
		OpBits:    uint32(fsnotify.Create),
	}
	engine.Enrich(&ev)

	if ev.Diff == nil {
		t.Fatalf("expected skipped diff")
	}
	if ev.Diff.Kind != model.DiffKindSkipped {
		t.Fatalf("expected skipped kind, got %s", ev.Diff.Kind)
	}
	if ev.Diff.SkippedReason != "binary_file" {
		t.Fatalf("expected binary_file skip reason, got %s", ev.Diff.SkippedReason)
	}
}
