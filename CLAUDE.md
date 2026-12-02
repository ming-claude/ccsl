# CCSL — Claude Code StatusLine

## Build & Test

- `make build` — build binary (`-trimpath -s -w`, `main.version` stamped from `git describe`)
- `make check` — fmt-check + vet + lint + test (race-enabled, pre-commit gate; same targets CI runs)
- `make fmt` — rewrite formatting. `make check` only reports and fails, it never mutates the tree
- `make test-integration` — end-to-end test (`-tags integration`) against a freshly built binary. Not part of `check`: it inherits the caller's `HOME`, so it reads the developer's real config and reaches the npm registry
- `make install` / `make i` — `go install` to GOPATH/bin, with the same build flags
- `go test ./...` — run all unit tests
- `golangci-lint run` — lint (errcheck enabled). Requires v2 (`.golangci.yml` schema). Install: `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest`
- CI runs the gate on `ubuntu-latest` and `macos-latest`. macOS is the primary target and the only platform that compiles the `//go:build darwin` files (`cmd/memory_darwin.go`), so a linux-only run proves nothing about them
- `.goreleaser.yml` and the Makefile must carry the same build flags — a released binary and a locally built one should differ only in the version string

## Architecture

- Single-process pipe model: CC pipes JSON via stdin → ccsl renders ANSI output to stdout; interactive TTY → config TUI
- `cmd/statusline.go` — main pipeline: stdin → concurrent fetch → render → stdout
- `cmd/config.go` — TUI config entry point (bubbletea)
- `internal/segment/` — the segment tree: each group implements `Group` (icon, title, priority, children), each leaf implements `Segment`
- `internal/render/` — ANSI primitives + line renderer with width budget + SmartAlign (see [docs/smartalign.md](docs/smartalign.md))
- `internal/transcript/` — JSONL parser with event normalization
- `internal/style/` — Nerd Font icon mapping + ANSI color styles
- `internal/config/` — config file loading and preset management
- `internal/claudedir/` — Claude Code config dir (`$CLAUDE_CONFIG_DIR`, default `~/.claude`); every path under it goes through here
- `internal/autocompact/` — resolves Claude Code's auto-compact window (env + settings precedence, and "auto" via the feature flag cached in `.claude.json`), which the stdin payload omits
- `internal/ratelimit/` — remembers each rate-limit window's last `resets_at` in `ccsl/cache/` so a window that just reset (dropped from the payload) shows 0% instead of reading as absent (Ultra has no 5h window)
- `internal/tui/` — bubbletea TUI components for config editor
- `internal/git/` — git status helpers (branch, diff stats)
- `internal/input/` — stdin reader and JSON payload parsing
- `internal/npm/` — npm (Claude Code) version checking
- `internal/pipeline/` — shared render pipeline (used by statusline and TUI preview)
- `internal/debug/` — opt-in JSONL diagnostics log
- `internal/snapshot/` — mirrors the raw payload to `statusline-snapshot.json` in the Claude config dir for external tools
- `themes/` — 8 embedded color themes (with block variants), go:embed in `themes/themes.go`
- `presets/` — 4 embedded preset configs (minimal/standard/full/dev)

There is no API client and no credential path: the npm dist-tags fetch is the binary's only network call. Usage, billing, rate limits, PR state and everything else arrive in the stdin payload, and new data must come from there too — an HTTP call on the render path costs more than the whole render.

## Host Contract

How Claude Code drives this binary. These are constraints, not preferences.

- **Exit 0, always.** A non-zero exit makes Claude Code discard our stdout entirely and render a blank row, however good the output was. A failed fetch degrades to a shorter line; it never becomes an exit code.
- **Every output line is trimmed and empty lines are deleted** before rendering, so leading whitespace and blank separator rows cannot be used for layout. Alignment has to be built from interior spacing.
- **Usable width is `COLUMNS - 4 - 2*padding`** (`padding` = `statusLine.padding`, default 0; the 4 is the footer's own `paddingX`). `COLUMNS` is authoritative: Claude Code captures our output instead of connecting us to the terminal, so ioctl probing reports the wrong thing or nothing at all.
- **Our ANSI is re-parsed and re-rendered semantically**, not passed through. SGR colours (16/256/truecolor), bold, dim, italic, underline, strikethrough, inverse and OSC 8 hyperlinks survive; every other escape — cursor movement, erases, blink, other OSC — is dropped. We control attributes, never the exact bytes on the wire.
- **Payload strings are untrusted.** They carry model names, paths, branch names and remote-derived URLs, and reach the terminal verbatim otherwise. `internal/input` strips control characters at the boundary (`StripControl`); segments downstream may assume the strings are clean.
- **Transcript usage must be deduplicated by `message.id`.** One API response is written as many JSONL lines, one per content block, each repeating the identical `usage` object. Summing per line over-counts several fold.

## Conventions

- JSON library: `github.com/goccy/go-json` (use `gojson` import alias, use `gojson.RawMessage` not `encoding/json.RawMessage`)
- Import cycle between segment ↔ style resolved via `IconResolver` function pointer in `segment.go`, registered by `style.init()`
- Nerd Font codepoints: use Go `\U000XXXXX` syntax, NOT JS-style surrogate pairs (`\uDBxx\uDExx`)
- `Segment.Render()` returns `*SegmentOutput` and no error. It must tolerate every data source being nil and return `nil` when it has nothing to show (graceful degradation)
- A group declares its children as data (`Children() []Child`), so rendering, the config TUI and the registry invariants read one list instead of three copies
- Segment disable key format: `"group.child"` (e.g., `"git.branch"`) in config's disabled map
- go:embed for presets lives in `presets/presets.go` (path relative to that file)
- Golden tests in `internal/render/testdata/` — regenerate with `go test ./internal/render/ -run TestGolden -update`
- Variable-width segments: `SegmentOutput.IsVariable=true` + `MinWidth` enables truncation by the width budget algorithm
- Pre-GA project: no backward compatibility concerns — refactor aggressively, no migration/compat shims needed
- Debug logging: all non-sensitive intermediate data (fetched values, computed state) should be included in the debug log entry (`internal/debug/`) for diagnostics
- **Adding a segment group**: register it in `registry_default.go`, then give it an icon in `internal/style/style.go`, a color in every `themes/*.json`, and a place in the presets that should show it. Forgetting one is caught by the invariant test in `internal/pipeline`, which derives the expectation from the registry — every registered group must resolve an icon and a color in every theme, and every group name used by a preset must exist in the registry. Do not maintain the list by hand; make the test pass
- Local-only docs (gitignored): `docs/superpowers/`, `docs/plans/`, `docs/brainstorms/` — superpowers skill specs/plans live here but are NOT committed
- Release tags: annotated, format `vX.Y.Z: <one-liner summary>` (e.g. `v0.3.0: channel-aware upgrade notice`)
