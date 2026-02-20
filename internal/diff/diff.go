package diff

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/fsnotify/fsnotify"
	"github.com/pmezard/go-difflib/difflib"

	"fswatcher/internal/git"
	"fswatcher/internal/model"
)

type Config struct {
	Root         string
	ShowDiff     bool
	MaxDiffBytes int
	MaxFileBytes int
	DetectGit    bool
}

type Engine struct {
	cfg Config

	repo *git.Repo

	mu        sync.Mutex
	snapshots map[string][]byte
}

func NewEngine(cfg Config) (*Engine, error) {
	engine := &Engine{
		cfg:       cfg,
		snapshots: make(map[string][]byte),
	}

	if cfg.DetectGit {
		repo, err := git.Discover(cfg.Root)
		if err != nil {
			return nil, err
		}
		engine.repo = repo
	}

	return engine, nil
}

func (e *Engine) Enrich(ev *model.Event) {
	if !e.cfg.ShowDiff || ev.Error != "" || ev.IsDir || !isDiffCandidate(ev) {
		return
	}

	absPath := ev.AbsPath
	if absPath == "" {
		absPath = ev.Path
	}
	if absPath == "" {
		return
	}

	if e.repo != nil && e.repo.IsInside(absPath) {
		relPath, err := e.repo.Relative(absPath)
		if err != nil {
			setError(ev, fmt.Sprintf("git relative path failed: %v", err))
			return
		}

		tracked, err := e.repo.IsTracked(relPath)
		if err != nil {
			setError(ev, fmt.Sprintf("git tracked check failed: %v", err))
		} else if tracked {
			ev.GitStatus = "tracked"
			diffText, err := e.repo.Diff(relPath)
			if err != nil {
				setError(ev, fmt.Sprintf("git diff failed: %v", err))
				return
			}
			if strings.TrimSpace(diffText) != "" {
				ev.Diff = e.diffFromText(model.DiffKindGit, diffText, absPath)
			}
			return
		}

		untracked, err := e.repo.IsUntracked(relPath)
		if err != nil {
			setError(ev, fmt.Sprintf("git untracked check failed: %v", err))
			ev.Diff = e.snapshotDiff(absPath, relPath, ev.Event)
			return
		}

		if untracked {
			ev.GitStatus = "untracked"
		} else {
			ev.GitStatus = "unknown"
		}
		ev.Diff = e.snapshotDiff(absPath, relPath, ev.Event)
		return
	}

	ev.GitStatus = "not_git"
	ev.Diff = e.snapshotDiff(absPath, filepath.Base(absPath), ev.Event)
}

func isDiffCandidate(ev *model.Event) bool {
	if ev.OpBits != 0 {
		op := fsnotify.Op(ev.OpBits)
		return op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) != 0
	}

	switch ev.Event {
	case model.EventCreate, model.EventWrite, model.EventRemove, model.EventRename:
		return true
	default:
		return false
	}
}

func (e *Engine) snapshotDiff(absPath, label, eventName string) *model.DiffResult {
	old, hasOld := e.getSnapshot(absPath)
	newData, reason := e.readCurrent(absPath, eventName)
	if reason != "" {
		if reason == "missing_file" && !hasOld {
			return nil
		}
		if reason == "binary_file" || reason == "file_too_large" || reason == "non_utf8" {
			if newData == nil {
				e.deleteSnapshot(absPath)
			}
			return &model.DiffResult{Kind: model.DiffKindSkipped, SkippedReason: reason}
		}
		if reason == "missing_file" {
			newData = nil
		} else {
			return &model.DiffResult{Kind: model.DiffKindSkipped, SkippedReason: reason}
		}
	}

	if !hasOld && len(newData) == 0 {
		return nil
	}

	if hasOld && bytes.Equal(old, newData) {
		return nil
	}

	kind := model.DiffKindSnapshot
	from := label + " (before)"
	to := label + " (after)"

	if !hasOld && newData != nil {
		kind = model.DiffKindFullFile
		limited, truncated := limitText(string(newData), e.cfg.MaxDiffBytes)
		e.setSnapshot(absPath, newData)
		return &model.DiffResult{
			Kind:      kind,
			Text:      limited,
			Language:  inferLanguage(absPath),
			Truncated: truncated,
		}
	}
	if newData == nil {
		to = "/dev/null"
	}

	diffText, err := unifiedDiff(from, to, old, newData)
	if err != nil {
		return &model.DiffResult{Kind: model.DiffKindSkipped, SkippedReason: "diff_failed"}
	}

	limited, truncated := limitText(diffText, e.cfg.MaxDiffBytes)

	if newData == nil {
		e.deleteSnapshot(absPath)
	} else {
		e.setSnapshot(absPath, newData)
	}

	return &model.DiffResult{
		Kind:      kind,
		Text:      limited,
		Language:  inferLanguage(absPath),
		Truncated: truncated,
	}
}

func (e *Engine) diffFromText(kind, text, path string) *model.DiffResult {
	limited, truncated := limitText(text, e.cfg.MaxDiffBytes)
	return &model.DiffResult{
		Kind:      kind,
		Text:      limited,
		Language:  inferLanguage(path),
		Truncated: truncated,
	}
}

func (e *Engine) readCurrent(path, eventName string) ([]byte, string) {
	if eventName == model.EventRemove {
		return nil, "missing_file"
	}

	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, "missing_file"
		}
		return nil, "stat_failed"
	}

	if info.IsDir() {
		return nil, "directory"
	}
	if e.cfg.MaxFileBytes > 0 && info.Size() > int64(e.cfg.MaxFileBytes) {
		return nil, "file_too_large"
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, "missing_file"
		}
		return nil, "read_failed"
	}

	if bytes.IndexByte(data, 0) >= 0 {
		return nil, "binary_file"
	}
	if !utf8.Valid(data) {
		return nil, "non_utf8"
	}

	return data, ""
}

func unifiedDiff(from, to string, oldData, newData []byte) (string, error) {
	ud := difflib.UnifiedDiff{
		A:        splitLines(string(oldData)),
		B:        splitLines(string(newData)),
		FromFile: from,
		ToFile:   to,
		Context:  3,
	}
	return difflib.GetUnifiedDiffString(ud)
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func limitText(text string, maxBytes int) (string, bool) {
	if maxBytes <= 0 || len(text) <= maxBytes {
		return text, false
	}

	marker := "\n... diff truncated ..."
	if maxBytes <= len(marker) {
		return marker[:maxBytes], true
	}

	return text[:maxBytes-len(marker)] + marker, true
}

func (e *Engine) getSnapshot(path string) ([]byte, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	data, ok := e.snapshots[path]
	if !ok {
		return nil, false
	}
	dup := make([]byte, len(data))
	copy(dup, data)
	return dup, true
}

func (e *Engine) setSnapshot(path string, data []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	dup := make([]byte, len(data))
	copy(dup, data)
	e.snapshots[path] = dup
}

func (e *Engine) deleteSnapshot(path string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.snapshots, path)
}

func setError(ev *model.Event, msg string) {
	if ev.Error == "" {
		ev.Error = msg
		return
	}
	ev.Error += "; " + msg
}

func inferLanguage(path string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch ext {
	case "":
		return "plaintext"
	case "yml":
		return "yaml"
	case "tf":
		return "hcl"
	case "js", "jsx":
		return "javascript"
	case "ts", "tsx":
		return "typescript"
	default:
		return ext
	}
}
