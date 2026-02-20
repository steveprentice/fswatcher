package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"fswatcher/internal/config"
	"fswatcher/internal/diff"
	"fswatcher/internal/events"
	"fswatcher/internal/model"
	"fswatcher/internal/render"
	"fswatcher/internal/watch"
)

type repeatableFlag []string

func (f *repeatableFlag) String() string {
	return strings.Join(*f, ",")
}

func (f *repeatableFlag) Set(value string) error {
	*f = append(*f, value)
	return nil
}

func main() {
	cfg := config.Default()

	var ignores repeatableFlag
	var noSyntax bool

	flag.StringVar(&cfg.Mode, "mode", cfg.Mode, "event mode: curated|raw")
	flag.StringVar(&cfg.Format, "format", cfg.Format, "output format: pretty|json")
	flag.BoolVar(&cfg.Recursive, "recursive", cfg.Recursive, "watch directories recursively")
	flag.BoolVar(&cfg.IgnorePresets, "ignore-presets", cfg.IgnorePresets, "use built-in ignore presets")
	flag.Var(&ignores, "ignore", "ignore path substring or glob (repeatable)")
	flag.BoolVar(&cfg.ShowDiff, "show-diff", cfg.ShowDiff, "compute diffs for write-like events")
	flag.IntVar(&cfg.MaxDiffBytes, "max-diff-bytes", cfg.MaxDiffBytes, "maximum bytes rendered per diff")
	flag.IntVar(&cfg.MaxFileBytes, "max-file-bytes", cfg.MaxFileBytes, "maximum file size to diff")
	flag.IntVar(&cfg.PollReadMS, "poll-read-ms", cfg.PollReadMS, "reserved for polling reads (0 disables)")
	flag.BoolVar(&noSyntax, "no-syntax", false, "disable syntax highlighting")
	flag.Usage = usage
	flag.Parse()

	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	cfg.Format = strings.ToLower(strings.TrimSpace(cfg.Format))
	cfg.Ignore = append(cfg.Ignore, ignores...)
	if noSyntax {
		cfg.Syntax = false
	}

	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		os.Exit(2)
	}

	roots, err := resolveRoots(flag.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	matcher := config.NewIgnoreMatcher(cfg.Ignore, cfg.IgnorePresets)

	renderer := render.New(cfg.Format, os.Stdout, cfg.Syntax)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	type rootContext struct {
		root   string
		engine *diff.Engine
	}

	rootContexts := make(map[string]rootContext, len(roots))
	watchers := make([]*watch.Watcher, 0, len(roots))
	streams := make([]<-chan watch.RawEvent, 0, len(roots))
	multiRoot := len(roots) > 1

	for _, root := range roots {
		watcher, err := watch.New(watch.Config{
			Root:      root,
			Recursive: cfg.Recursive,
			Ignore:    matcher,
		})
		if err != nil {
			closeAll(watchers)
			fmt.Fprintf(os.Stderr, "failed to initialize watcher for %q: %v\n", root, err)
			os.Exit(1)
		}
		watchers = append(watchers, watcher)
		streams = append(streams, watcher.Run(ctx))

		engine, err := diff.NewEngine(diff.Config{
			Root:         root,
			ShowDiff:     cfg.ShowDiff,
			MaxDiffBytes: cfg.MaxDiffBytes,
			MaxFileBytes: cfg.MaxFileBytes,
			DetectGit:    true,
		})
		if err != nil {
			closeAll(watchers)
			fmt.Fprintf(os.Stderr, "failed to initialize diff engine for %q: %v\n", root, err)
			os.Exit(1)
		}
		rootContexts[root] = rootContext{
			root:   root,
			engine: engine,
		}

		startPath := filepath.ToSlash(root)
		if multiRoot {
			startPath = fmt.Sprintf("[%s] .", filepath.ToSlash(root))
		}
		renderer.Render(model.Event{
			Timestamp: time.Now(),
			Event:     "START",
			Path:      startPath,
			Mode:      cfg.Mode,
		})
	}
	defer closeAll(watchers)

	stream := mergeStreams(ctx, streams...)
	for raw := range stream {
		mapped := events.Map(raw, cfg.Mode)
		rootCtx, ok := rootContexts[raw.Root]
		if !ok && len(roots) == 1 {
			rootCtx = rootContexts[roots[0]]
			ok = true
		}
		for i := range mapped {
			ev := mapped[i]
			if ok {
				ev.Path = displayPath(rootCtx.root, ev.Path, multiRoot)
			} else if ev.Path != "" {
				ev.Path = filepath.ToSlash(ev.Path)
			}
			if cfg.ShowDiff && ok {
				rootCtx.engine.Enrich(&ev)
			}
			renderer.Render(ev)
		}
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: fswatcher [flags] [path ...]\n\n")
	flag.PrintDefaults()
}

func displayPath(root, path string, includeRoot bool) string {
	p := toDisplayPath(root, path)
	if !includeRoot {
		return p
	}
	if p == "" {
		return fmt.Sprintf("[%s]", filepath.ToSlash(root))
	}
	return fmt.Sprintf("[%s] %s", filepath.ToSlash(root), p)
}

func toDisplayPath(root, path string) string {
	if root == "" {
		return filepath.ToSlash(path)
	}
	if path == "" {
		return ""
	}

	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	if rel == "." {
		return "."
	}

	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(path)
	}

	return filepath.ToSlash(rel)
}

func resolveRoots(args []string) ([]string, error) {
	if len(args) == 0 {
		args = []string{"."}
	}

	roots := make([]string, 0, len(args))
	seen := make(map[string]struct{}, len(args))
	for _, in := range args {
		absRoot, err := filepath.Abs(in)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve path %q: %w", in, err)
		}
		info, err := os.Stat(absRoot)
		if err != nil {
			return nil, fmt.Errorf("failed to access path %q: %w", absRoot, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("path is not a directory: %q", absRoot)
		}
		absRoot = filepath.Clean(absRoot)
		if _, exists := seen[absRoot]; exists {
			continue
		}
		seen[absRoot] = struct{}{}
		roots = append(roots, absRoot)
	}

	return roots, nil
}

func closeAll(watchers []*watch.Watcher) {
	for _, w := range watchers {
		_ = w.Close()
	}
}

func mergeStreams(ctx context.Context, streams ...<-chan watch.RawEvent) <-chan watch.RawEvent {
	out := make(chan watch.RawEvent, 256)
	var wg sync.WaitGroup
	wg.Add(len(streams))

	for _, stream := range streams {
		s := stream
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case ev, ok := <-s:
					if !ok {
						return
					}
					select {
					case out <- ev:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}

	go func() {
		wg.Wait()
		close(out)
	}()

	return out
}
