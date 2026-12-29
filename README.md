# CCSL — Claude Code StatusLine

A custom status line for [Claude Code](https://docs.anthropic.com/en/docs/claude-code) that displays real-time session information using Nerd Font icons and ANSI colors.

**Standard preset:**

![Standard preset](images/standard.png)

**Full preset:**

![Full preset](images/full.png)

## Features

- **19 segment groups** — model, git, pull request, repo, context window, tokens, prompt cache, cost, API usage, weekly stats, version, session, speed, diff, activity, live, cwd, clock, environment
- **8 color themes** — Catppuccin, Cyberpunk, Dracula, Gruvbox, High Contrast, Monochrome, Nord, Solarized Light (with block variants)
- **4 presets** — minimal, standard, full, dev
- **TUI config editor** — run `ccsl` interactively to configure themes, presets, and segments
- **SmartAlign rendering** — intelligent width management with cross-line alignment
- **Variable-width segments** — graceful truncation when terminal space is limited

## Install

### Pre-built binary (recommended)

```sh
curl -sSfL https://raw.githubusercontent.com/ming-claude/ccsl/main/install.sh | sh
```

Or download from [GitHub Releases](https://github.com/ming-claude/ccsl/releases) and place the binary in your `PATH`.

### Go install

Requires Go 1.26+:

```sh
go install github.com/ming-claude/ccsl@latest
```

### Build from source

```sh
git clone https://github.com/ming-claude/ccsl.git
cd ccsl
make build
# binary: ./ccsl
```

## Setup

Add to `~/.claude/settings.json`:

```json
{
  "statusLine": {
    "type": "command",
    "command": "ccsl"
  }
}
```

Claude Code will pipe session data to `ccsl` via stdin, and `ccsl` renders the status line to stdout.

### Status line settings

Claude Code accepts three more keys inside `statusLine`, and they change what `ccsl` can show:

```json
{
  "statusLine": {
    "type": "command",
    "command": "ccsl",
    "refreshInterval": 5,
    "padding": 0,
    "hideVimModeIndicator": true
  }
}
```

- **`refreshInterval`** — seconds between repaints, minimum 1. Without it the status line is only redrawn when something happens (a new assistant message, `/model`, `/compact`, a permission-mode change), and those triggers go quiet while the session sits idle — so the clock, the session timer and every other time-based segment freeze at their last value. Set it if you use them.
- **`padding`** — columns of horizontal padding Claude Code adds on each side of the status line. It comes out of the width `ccsl` has to work with: usable width is `COLUMNS - 4 - 2 × padding`, so a large padding means earlier truncation.
- **`hideVimModeIndicator`** — hides Claude Code's own vim mode indicator. Set it to `true` when `ccsl` renders the mode itself (the `env.vim_mode` segment), otherwise it is shown twice.

## Configuration

Run `ccsl` directly in a terminal (not piped) to open the TUI config editor:

```sh
ccsl
```

The config editor lets you:
- Choose a color theme
- Select a preset layout
- Enable/disable individual segments

Config is saved to `~/.claude/ccsl/config.json`.

ccsl follows Claude Code's `CLAUDE_CONFIG_DIR`: when it is set, `settings.json`, the `ccsl/` directory (config, cache, debug log) and `statusline-snapshot.json` all live under that directory instead of `~/.claude`. Set it in the environment Claude Code starts from — the statusline inherits it — and in the shell where you run the `ccsl` config editor.

The context segments measure usage against the auto-compact window when one caps the model's: `CLAUDE_CODE_AUTO_COMPACT_WINDOW`, or `autoCompactWindow` / `modelSettings.<model>.autoCompactWindow` in the user, project or local `settings.json` (same precedence as Claude Code). With `autoCompactWindow: 500000` on a 1M model the segment reads `23% 116k/500k` rather than `12% 116k/1M`. Claude Code compacts about 33k tokens before the window (20k output reserve + 13k buffer). Unset or `"auto"` follows Claude Code 2.1.334+: on 1M-context models it lowers the window to a server-tuned size (currently 400k) that it caches in `.claude.json` (`~/.claude.json`, or `$CLAUDE_CONFIG_DIR/.claude.json`) rather than writing to settings; ccsl reads it from there. A session whose context already outgrew that size keeps the full window, as in Claude Code. `/autocompact 1m` opts out.

## Themes

| Theme | Style | Description |
|-------|-------|-------------|
| Catppuccin | Dark, soft pastel | Community-favorite warm dark theme |
| Cyberpunk | Dark, neon | Hot pink, electric blue, fluorescent green |
| Dracula | Dark, saturated | High-saturation cool dark theme |
| Gruvbox | Dark, warm | Earthy warm tones with yellow-green accents |
| High Contrast | Dark, accessible | WCAG AA compliant bright-on-black |
| Monochrome | Dark, minimal | Single cyan hue, brightness-only differentiation |
| Nord | Dark, arctic | Cool blue-grey, low saturation |
| Solarized Light | Light (block only) | Solarized official light palette |

Each theme has both non-block and block variants, except Solarized Light (block only).

## Presets

- **minimal** — single line: model, context, cost, git (compact overview)
- **standard** — 3 lines: model/cwd/git, context/tokens/cache/cost, usage/version
- **full** — 5 lines: all 16 segment groups enabled
- **dev** — 4 lines: model/context/tokens/cache/cost, usage stats, git/diff, activity

The cache segment shows the prompt-cache hit rate and cache lifetime when Claude Code supplies `prompt_cache`. The 5-hour and 7-day usage segments are separate: if Claude Code omits `rate_limits` (as it can with third-party providers), ccsl hides those segments rather than showing `loading...` or assuming 0% usage.

## Requirements

- A terminal with [Nerd Font](https://www.nerdfonts.com/) installed (for icons)
- Claude Code with status line support

## Disclaimer

This is an **unofficial community project** and is not affiliated with, endorsed by, or sponsored by Anthropic. "Claude" is a trademark of Anthropic. This project uses the name solely to describe its functionality as a status line for Claude Code.

## License

[MIT](LICENSE)
