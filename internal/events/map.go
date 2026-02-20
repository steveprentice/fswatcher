package events

import (
	"fmt"

	"github.com/fsnotify/fsnotify"

	"fswatcher/internal/model"
	"fswatcher/internal/watch"
)

type opMapping struct {
	bit  fsnotify.Op
	name string
}

var curatedMappings = []opMapping{
	{bit: fsnotify.Create, name: model.EventCreate},
	{bit: fsnotify.Write, name: model.EventWrite},
	{bit: fsnotify.Remove, name: model.EventRemove},
	{bit: fsnotify.Rename, name: model.EventRename},
	{bit: fsnotify.Chmod, name: model.EventChmod},
}

func Map(raw watch.RawEvent, mode string) []model.Event {
	if raw.Error != nil {
		return []model.Event{{
			Timestamp: raw.Time,
			Event:     model.EventError,
			Mode:      mode,
			Error:     raw.Error.Error(),
		}}
	}

	if mode == model.ModeRaw {
		op := raw.Op.String()
		if op == "" {
			op = fmt.Sprintf("0x%x", uint32(raw.Op))
		}

		return []model.Event{{
			Timestamp: raw.Time,
			Event:     model.EventRaw,
			Path:      raw.Path,
			AbsPath:   raw.Path,
			Op:        op,
			Mode:      model.ModeRaw,
			IsDir:     raw.IsDir,
			OpBits:    uint32(raw.Op),
		}}
	}

	events := make([]model.Event, 0, len(curatedMappings))
	op := raw.Op.String()
	if op == "" {
		op = fmt.Sprintf("0x%x", uint32(raw.Op))
	}

	for _, mapping := range curatedMappings {
		if raw.Op&mapping.bit == 0 {
			continue
		}
		events = append(events, model.Event{
			Timestamp: raw.Time,
			Event:     mapping.name,
			Path:      raw.Path,
			AbsPath:   raw.Path,
			Op:        op,
			Mode:      model.ModeCurated,
			IsDir:     raw.IsDir,
			OpBits:    uint32(raw.Op),
		})
	}

	if len(events) > 0 {
		return events
	}

	return []model.Event{{
		Timestamp: raw.Time,
		Event:     model.EventRaw,
		Path:      raw.Path,
		AbsPath:   raw.Path,
		Op:        op,
		Mode:      model.ModeCurated,
		IsDir:     raw.IsDir,
		OpBits:    uint32(raw.Op),
	}}
}
