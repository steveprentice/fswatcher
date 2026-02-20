package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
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

	if flag.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "expected zero or one path argument")
		usage()
		os.Exit(2)
	}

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

	root := "."
	if flag.NArg() == 1 {
		root = flag.Arg(0)
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to resolve path %q: %v\n", root, err)
		os.Exit(1)
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to access path %q: %v\n", absRoot, err)
		os.Exit(1)
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "path is not a directory: %q\n", absRoot)
		os.Exit(1)
	}
	cfg.Root = absRoot

	matcher := config.NewIgnoreMatcher(cfg.Ignore, cfg.IgnorePresets)
	watcher, err := watch.New(watch.Config{
		Root:      cfg.Root,
		Recursive: cfg.Recursive,
		Ignore:    matcher,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize watcher: %v\n", err)
		os.Exit(1)
	}
	defer watcher.Close()

	diffEngine, err := diff.NewEngine(diff.Config{
		Root:         cfg.Root,
		ShowDiff:     cfg.ShowDiff,
		MaxDiffBytes: cfg.MaxDiffBytes,
		MaxFileBytes: cfg.MaxFileBytes,
		DetectGit:    true,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize diff engine: %v\n", err)
		os.Exit(1)
	}

	renderer := render.New(cfg.Format, os.Stdout, cfg.Syntax)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	renderer.Render(model.Event{
		Timestamp: time.Now(),
		Event:     "START",
		Path:      filepath.ToSlash(cfg.Root),
		Mode:      cfg.Mode,
	})

	stream := watcher.Run(ctx)
	for raw := range stream {
		mapped := events.Map(raw, cfg.Mode)
		for i := range mapped {
			ev := mapped[i]
			ev.Path = toDisplayPath(cfg.Root, ev.Path)
			if cfg.ShowDiff {
				diffEngine.Enrich(&ev)
			}
			renderer.Render(ev)
		}
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: fswatcher [flags] [path]\n\n")
	flag.PrintDefaults()
}

func toDisplayPath(root, path string) string {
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
