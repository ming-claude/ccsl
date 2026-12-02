package segment

import "github.com/ming-claude/ccsl/internal/autocompact"

// contextUsage reports how full the context window is, and the window size.
//
// The payload's current_usage is authoritative, but Claude Code sets it to
// null until the first API response of a session and again after /compact.
// The transcript's last answerable turn covers that gap — it is the same entry
// Claude Code measures the window against. When neither has anything the
// session has not called the API yet, so the window really is empty and 0 is
// the honest answer rather than a missing one.
//
// The size is the effective window (see effectiveWindow), not necessarily the
// payload's context_window_size.
//
// The token count deliberately excludes output tokens, matching the formula
// behind the payload's used_percentage.
func contextUsage(ctx *RenderContext) (used, size int, ok bool) {
	if ctx.Stdin == nil || ctx.Stdin.ContextWindow == nil {
		return 0, 0, false
	}
	cw := ctx.Stdin.ContextWindow
	size = effectiveWindow(cw.ContextWindowSize, ctx.AutoCompact)
	if size <= 0 {
		return 0, 0, false
	}

	if n, has := cw.InputTokens(); has {
		return n, size, true
	}
	if ctx.Transcript != nil {
		t := ctx.Transcript.LastTurn
		if n := t.InputTokens + t.CacheCreationInputTokens + t.CacheReadInputTokens; n > 0 {
			return n, size, true
		}
	}
	return 0, size, true
}

// contextPercent reports the percentage of the window in use. It prefers the
// percentage Claude Code computed, which is rounded and clamped, and derives
// one from contextUsage when the payload has none — or when an auto-compact
// window caps the session, since Claude Code's figure is always measured
// against the model's full window.
func contextPercent(ctx *RenderContext) (int, bool) {
	if ctx.Stdin != nil && ctx.Stdin.ContextWindow != nil {
		cw := ctx.Stdin.ContextWindow
		capped := effectiveWindow(cw.ContextWindowSize, ctx.AutoCompact) != cw.ContextWindowSize
		if p := cw.UsedPercentage; p != nil && !capped {
			return *p, true
		}
	}
	used, size, ok := contextUsage(ctx)
	if !ok {
		return 0, false
	}
	pct := (used*100 + size/2) / size
	if pct > 100 {
		pct = 100
	}
	return pct, true
}

// effectiveWindow is the window the session actually compacts at. Claude Code
// reports context_window_size as the model's full window even when
// CLAUDE_CODE_AUTO_COMPACT_WINDOW, the autoCompactWindow setting or its own
// "auto" choice caps the session below it; ac is that cap, resolved by
// internal/autocompact, and nil when none applies. A cap above the model's
// window changes nothing.
func effectiveWindow(modelWindow int, ac *autocompact.Window) int {
	if ac != nil && ac.Tokens > 0 && (modelWindow <= 0 || ac.Tokens < modelWindow) {
		return ac.Tokens
	}
	return modelWindow
}
