package events

import (
	"errors"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"

	"fswatcher/internal/model"
	"fswatcher/internal/watch"
)

func TestMapCuratedExplodesOps(t *testing.T) {
	raw := watch.RawEvent{
		Time: time.Unix(1, 0),
		Path: "/tmp/example.txt",
		Op:   fsnotify.Create | fsnotify.Write,
	}

	events := Map(raw, model.ModeCurated)
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[0].Event != model.EventCreate {
		t.Fatalf("expected first event %s, got %s", model.EventCreate, events[0].Event)
	}
	if events[1].Event != model.EventWrite {
		t.Fatalf("expected second event %s, got %s", model.EventWrite, events[1].Event)
	}
}

func TestMapRaw(t *testing.T) {
	raw := watch.RawEvent{
		Time: time.Unix(1, 0),
		Path: "/tmp/example.txt",
		Op:   fsnotify.Rename,
	}

	events := Map(raw, model.ModeRaw)
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != model.EventRaw {
		t.Fatalf("expected event %s, got %s", model.EventRaw, events[0].Event)
	}
	if events[0].Op != fsnotify.Rename.String() {
		t.Fatalf("expected op %q, got %q", fsnotify.Rename.String(), events[0].Op)
	}
}

func TestMapError(t *testing.T) {
	raw := watch.RawEvent{
		Time:  time.Unix(1, 0),
		Error: errors.New("boom"),
	}

	events := Map(raw, model.ModeCurated)
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != model.EventError {
		t.Fatalf("expected %s event, got %s", model.EventError, events[0].Event)
	}
}
