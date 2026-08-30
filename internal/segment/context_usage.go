package segment

// contextUsage reports how full the context window is, and the window size.
//
// The payload's current_usage is authoritative, but Claude Code sets it to
// null until the first API response of a session and again after /compact.
// The transcript's last answerable turn covers that gap — it is the same entry
// Claude Code measures the window against. When neither has anything the
// session has not called the API yet, so the window really is empty and 0 is
// the honest answer rather than a missing one.
//
// The token count deliberately excludes output tokens, matching the formula
// behind the payload's used_percentage.
func contextUsage(ctx *RenderContext) (used, size int, ok bool) {
	if ctx.Stdin == nil || ctx.Stdin.ContextWindow == nil {
		return 0, 0, false
	}
	cw := ctx.Stdin.ContextWindow
	size = cw.ContextWindowSize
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
// one from contextUsage only when the payload has none.
func contextPercent(ctx *RenderContext) (int, bool) {
	if ctx.Stdin != nil && ctx.Stdin.ContextWindow != nil {
		if p := ctx.Stdin.ContextWindow.UsedPercentage; p != nil {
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
