package config

import (
	"fmt"
	"path/filepath"
	"strings"

	"fswatcher/internal/model"
)

var defaultIgnorePresets = []string{
	"/.git/",
	"/node_modules/",
	"/dist/",
	"/build/",
	"/target/",
	"/.next/",
	"/.cache/",
}

type AppConfig struct {
	Root          string
	Mode          string
	Format        string
	Recursive     bool
	Ignore        []string
	IgnorePresets bool
	ShowDiff      bool
	MaxDiffBytes  int
	MaxFileBytes  int
	PollReadMS    int
	Syntax        bool
}

func Default() AppConfig {
	return AppConfig{
		Mode:          model.ModeCurated,
		Format:        model.FormatPretty,
		Recursive:     true,
		IgnorePresets: true,
		ShowDiff:      true,
		MaxDiffBytes:  256 * 1024,
		MaxFileBytes:  1024 * 1024,
		PollReadMS:    0,
		Syntax:        true,
	}
}

func (c AppConfig) Validate() error {
	switch c.Mode {
	case model.ModeCurated, model.ModeRaw:
	default:
		return fmt.Errorf("invalid mode %q (expected curated or raw)", c.Mode)
	}

	switch c.Format {
	case model.FormatPretty, model.FormatJSON:
	default:
		return fmt.Errorf("invalid format %q (expected pretty or json)", c.Format)
	}

	if c.MaxDiffBytes < 0 {
		return fmt.Errorf("max diff bytes must be >= 0")
	}
	if c.MaxFileBytes < 0 {
		return fmt.Errorf("max file bytes must be >= 0")
	}
	if c.PollReadMS < 0 {
		return fmt.Errorf("poll-read-ms must be >= 0")
	}

	return nil
}

type IgnoreMatcher struct {
	patterns []string
}

func NewIgnoreMatcher(custom []string, includePresets bool) IgnoreMatcher {
	patterns := make([]string, 0, len(defaultIgnorePresets)+len(custom))
	if includePresets {
		patterns = append(patterns, defaultIgnorePresets...)
	}

	for _, entry := range custom {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		patterns = append(patterns, entry)
	}

	return IgnoreMatcher{patterns: patterns}
}

func (m IgnoreMatcher) Match(path string, isDir bool) bool {
	if len(m.patterns) == 0 {
		return false
	}

	normalized := filepath.ToSlash(filepath.Clean(path))
	normalized = "/" + strings.TrimPrefix(normalized, "/")
	if isDir && !strings.HasSuffix(normalized, "/") {
		normalized += "/"
	}

	for _, pattern := range m.patterns {
		if pattern == "" {
			continue
		}

		if strings.Contains(normalized, pattern) {
			return true
		}

		trimmed := strings.TrimPrefix(normalized, "/")
		if ok, _ := filepath.Match(pattern, trimmed); ok {
			return true
		}

		if ok, _ := filepath.Match(pattern, filepath.Base(trimmed)); ok {
			return true
		}
	}

	return false
}
