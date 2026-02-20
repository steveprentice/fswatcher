package config

import "testing"

func TestIgnoreMatcherPresets(t *testing.T) {
	matcher := NewIgnoreMatcher(nil, true)

	if !matcher.Match("/tmp/work/.git/objects", true) {
		t.Fatalf("expected .git path to be ignored")
	}
	if matcher.Match("/tmp/work/src/main.go", false) {
		t.Fatalf("did not expect source file to be ignored")
	}
}

func TestIgnoreMatcherCustomPattern(t *testing.T) {
	matcher := NewIgnoreMatcher([]string{"*.tmp", "vendor"}, false)

	if !matcher.Match("/tmp/work/foo.tmp", false) {
		t.Fatalf("expected glob to match")
	}
	if !matcher.Match("/tmp/work/vendor/pkg/a.go", true) {
		t.Fatalf("expected substring pattern to match")
	}
}
