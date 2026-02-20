# fswatcher

`fswatcher` is a terminal-first Go CLI that watches a directory tree and prints colorful event logs with optional diffs.

## Features

- Recursive directory watching (default)
- Curated event mode (default) and raw backend event mode
- Pretty color output (default) and JSON line output
- Git-aware diffs for tracked files
- Full-file render for new/untracked text files
- Snapshot-based diffs for non-git paths
- Ignore presets for noisy paths (`.git`, `node_modules`, `dist`, `build`, `target`, `.next`, `.cache`)

## Usage

```bash
go run ./cmd/fswatcher [flags] [path ...]
```

If no paths are provided, current directory is used.
If multiple paths are provided, each directory is watched concurrently.
In multi-path mode, displayed paths are prefixed with the source root.

### Common flags

```bash
--mode curated|raw
--format pretty|json
--recursive
--ignore-presets
--ignore <pattern>      # repeatable
--show-diff
--max-diff-bytes <n>
--max-file-bytes <n>
--poll-read-ms <n>      # reserved
--no-syntax
```

## Notes

- `READ` events are best-effort and backend dependent; most platforms expose create/write/remove/rename/chmod reliably.
- Binary and oversized files are logged with `diff skipped` reasons.

## Make Targets

```bash
make build
make test
make install
```

- `make build` writes `bin/fswatcher`.
- `make install` installs to `GOBIN` if set, otherwise `$(go env GOPATH)/bin` (typically `~/go/bin`).
