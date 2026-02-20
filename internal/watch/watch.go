package watch

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"fswatcher/internal/config"
)

type Config struct {
	Root      string
	Recursive bool
	Ignore    config.IgnoreMatcher
}

type RawEvent struct {
	Time  time.Time
	Root  string
	Path  string
	Op    fsnotify.Op
	IsDir bool
	Error error
}

type Watcher struct {
	backend *fsnotify.Watcher
	cfg     Config

	mu      sync.Mutex
	watched map[string]struct{}
}

func New(cfg Config) (*Watcher, error) {
	backend, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	w := &Watcher{
		backend: backend,
		cfg:     cfg,
		watched: make(map[string]struct{}),
	}

	if cfg.Recursive {
		if err := w.addRecursive(cfg.Root); err != nil {
			_ = backend.Close()
			return nil, err
		}
	} else if err := w.addDir(cfg.Root); err != nil {
		_ = backend.Close()
		return nil, err
	}

	return w, nil
}

func (w *Watcher) Close() error {
	return w.backend.Close()
}

func (w *Watcher) Run(ctx context.Context) <-chan RawEvent {
	out := make(chan RawEvent, 256)

	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-w.backend.Events:
				if !ok {
					return
				}
				w.handleEvent(out, ev)
			case err, ok := <-w.backend.Errors:
				if !ok {
					return
				}
				out <- RawEvent{Time: time.Now(), Root: w.cfg.Root, Error: err}
			}
		}
	}()

	return out
}

func (w *Watcher) handleEvent(out chan<- RawEvent, ev fsnotify.Event) {
	path := filepath.Clean(ev.Name)
	isDir := w.isDir(path)

	if w.cfg.Ignore.Match(path, isDir) {
		return
	}

	if w.cfg.Recursive && ev.Op&fsnotify.Create != 0 && isDir {
		_ = w.addRecursive(path)
	}

	if isDir && (ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0) {
		w.removeDir(path)
	}

	out <- RawEvent{
		Time:  time.Now(),
		Root:  w.cfg.Root,
		Path:  path,
		Op:    ev.Op,
		IsDir: isDir,
	}
}

func (w *Watcher) addRecursive(root string) error {
	return filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}

		if path != w.cfg.Root && w.cfg.Ignore.Match(path, true) {
			return filepath.SkipDir
		}

		if err := w.addDir(path); err != nil {
			return err
		}
		return nil
	})
}

func (w *Watcher) addDir(dir string) error {
	dir = filepath.Clean(dir)

	w.mu.Lock()
	if _, ok := w.watched[dir]; ok {
		w.mu.Unlock()
		return nil
	}
	w.mu.Unlock()

	if err := w.backend.Add(dir); err != nil {
		return err
	}

	w.mu.Lock()
	w.watched[dir] = struct{}{}
	w.mu.Unlock()
	return nil
}

func (w *Watcher) removeDir(dir string) {
	dir = filepath.Clean(dir)
	w.mu.Lock()
	if _, ok := w.watched[dir]; !ok {
		w.mu.Unlock()
		return
	}
	delete(w.watched, dir)
	w.mu.Unlock()
	_ = w.backend.Remove(dir)
}

func (w *Watcher) isDir(path string) bool {
	info, err := os.Stat(path)
	if err == nil {
		return info.IsDir()
	}

	w.mu.Lock()
	_, ok := w.watched[path]
	w.mu.Unlock()
	return ok
}
