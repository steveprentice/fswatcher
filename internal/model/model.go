package model

import "time"

const (
	ModeCurated = "curated"
	ModeRaw     = "raw"
)

const (
	FormatPretty = "pretty"
	FormatJSON   = "json"
)

const (
	EventCreate = "CREATE"
	EventWrite  = "WRITE"
	EventRemove = "REMOVE"
	EventRename = "RENAME"
	EventChmod  = "CHMOD"
	EventRead   = "READ"
	EventRaw    = "RAW"
	EventError  = "ERROR"
)

const (
	DiffKindGit      = "git"
	DiffKindSnapshot = "snapshot"
	DiffKindFullFile = "full_file"
	DiffKindSkipped  = "skipped"
)

type DiffResult struct {
	Kind          string `json:"kind"`
	Text          string `json:"text,omitempty"`
	Language      string `json:"language,omitempty"`
	SkippedReason string `json:"skipped_reason,omitempty"`
	Truncated     bool   `json:"truncated,omitempty"`
}

type Event struct {
	Timestamp time.Time   `json:"ts"`
	Event     string      `json:"event"`
	Path      string      `json:"path"`
	Op        string      `json:"op,omitempty"`
	Mode      string      `json:"mode"`
	IsDir     bool        `json:"is_dir,omitempty"`
	GitStatus string      `json:"git_status,omitempty"`
	Diff      *DiffResult `json:"diff,omitempty"`
	Error     string      `json:"error,omitempty"`

	AbsPath string `json:"-"`
	OpBits  uint32 `json:"-"`
}
