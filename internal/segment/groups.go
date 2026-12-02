package segment

import "strings"

// The status line's groups. A group owns one cell of a row: it carries the
// icon, title and priority the renderer needs, and declares its children as
// data so that rendering, the config TUI and the registry invariant test all
// read the same list.
//
// Adding a group means adding it here, registering it in registry_default.go,
// and giving it an icon and a theme colour; TestRegistryInvariants in
// internal/pipeline fails until the last two are done.

// ModelGroup shows the active model.
type ModelGroup struct{}

func (g *ModelGroup) Name() string                   { return "model" }
func (g *ModelGroup) DefaultTitle() string           { return "" }
func (g *ModelGroup) DefaultIcon(m StyleMode) string { return resolveIcon("model", m) }
func (g *ModelGroup) DefaultPriority() int           { return 7 }
func (g *ModelGroup) Children() []Child {
	return []Child{
		{Key: "model", Seg: &ModelSegment{}},
		{Key: "served_model", Seg: &ServedModelSegment{}, Need: NeedTranscript},
		{Key: "fast_mode", Seg: &FastModeSegment{}},
		{Key: "thinking", Seg: &ThinkingSegment{}},
	}
}
func (g *ModelGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// GitGroup shows branch, worktree and working-tree churn.
type GitGroup struct{}

func (g *GitGroup) Name() string                   { return "git" }
func (g *GitGroup) DefaultTitle() string           { return "" }
func (g *GitGroup) DefaultIcon(m StyleMode) string { return resolveIcon("git", m) }
func (g *GitGroup) DefaultPriority() int           { return 6 }

func (g *GitGroup) Children() []Child {
	return []Child{
		{Key: "branch", Seg: &GitBranchSegment{}, WithDetail: true, Need: NeedGit},
		{Key: "worktree", Seg: &GitWorktreeSegment{}},
		{Key: "worktree_name", Seg: &GitWorktreeNameSegment{}},
		{Key: "changes", Seg: &GitChangesSegment{}, Need: NeedGit},
		{Key: "insertions", Seg: &GitInsertionsSegment{}, Need: NeedGit},
		{Key: "deletions", Seg: &GitDeletionsSegment{}, Glue: "/", Need: NeedGit},
	}
}

func (g *GitGroup) Render(ctx *RenderContext) *SegmentOutput {
	parts := RenderChildren(ctx, g.Name(), g.Children())
	if len(parts) == 0 {
		return nil
	}
	return &SegmentOutput{Primary: strings.Join(parts, " "), IsVariable: true, MinWidth: 15}
}

// ContextGroup shows how full the context window is.
type ContextGroup struct{}

func (g *ContextGroup) Name() string                   { return "context" }
func (g *ContextGroup) DefaultTitle() string           { return "" }
func (g *ContextGroup) DefaultIcon(m StyleMode) string { return resolveIcon("context", m) }
func (g *ContextGroup) DefaultPriority() int           { return 7 }

func (g *ContextGroup) Children() []Child {
	return []Child{
		{Key: "bar", Seg: &ContextBarSegment{}, Need: NeedAutoCompact},
		{Key: "pct", Seg: &ContextPctSegment{}, Need: NeedAutoCompact},
		{Key: "length", Seg: &ContextLengthSegment{}, Need: NeedAutoCompact},
		{Key: "compact_headroom", Seg: &CompactHeadroomSegment{}, Prefix: "⇣", Need: NeedAutoCompact},
	}
}

func (g *ContextGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// TokensGroup shows token counts, input and output glued into one figure and
// cache and total into another.
type TokensGroup struct{}

func (g *TokensGroup) Name() string                   { return "tokens" }
func (g *TokensGroup) DefaultTitle() string           { return "" }
func (g *TokensGroup) DefaultIcon(m StyleMode) string { return resolveIcon("tokens", m) }
func (g *TokensGroup) DefaultPriority() int           { return 5 }

func (g *TokensGroup) Children() []Child {
	return []Child{
		{Key: "input", Seg: &TokensInputSegment{}, Suffix: "↑", Need: NeedTranscript},
		{Key: "output", Seg: &TokensOutputSegment{}, Suffix: "↓", Glue: "/", Need: NeedTranscript},
		{Key: "cached", Seg: &TokensCachedSegment{}, Suffix: "♻", Need: NeedTranscript},
		{Key: "total", Seg: &TokensTotalSegment{}, Glue: "/", Need: NeedTranscript},
		{Key: "thinking_tokens", Seg: &ThinkingTokensSegment{}, Need: NeedTranscript},
	}
}

func (g *TokensGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// CacheGroup shows the prompt cache's health: how long the cached prefix stays
// warm (or what going cold will cost) and the session's hit ratio, e.g.
// "52m 72% hit" or "cold ↻50k 72% hit". Claude Code reports it in the payload,
// so it costs no fetch; it is absent until the first response.
type CacheGroup struct{}

func (g *CacheGroup) Name() string                   { return "cache" }
func (g *CacheGroup) DefaultTitle() string           { return "" }
func (g *CacheGroup) DefaultIcon(m StyleMode) string { return resolveIcon("cache", m) }
func (g *CacheGroup) DefaultPriority() int           { return 5 }
func (g *CacheGroup) Children() []Child {
	return []Child{
		{Key: "ttl", Seg: &CacheTTLSegment{}},
		{Key: "hit", Seg: &CacheHitSegment{}},
	}
}
func (g *CacheGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// CostGroup shows the session's estimated spend.
type CostGroup struct{}

func (g *CostGroup) Name() string                   { return "cost" }
func (g *CostGroup) DefaultTitle() string           { return "" }
func (g *CostGroup) DefaultIcon(m StyleMode) string { return resolveIcon("cost", m) }
func (g *CostGroup) DefaultPriority() int           { return 6 }
func (g *CostGroup) Children() []Child {
	return []Child{{Key: "session_cost", Seg: &SessionCostSegment{}}}
}
func (g *CostGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// UsageGroup shows the rolling 5-hour rate limit.
type UsageGroup struct{}

func (g *UsageGroup) Name() string                   { return "usage_5hour" }
func (g *UsageGroup) DefaultTitle() string           { return "" }
func (g *UsageGroup) DefaultIcon(m StyleMode) string { return resolveIcon("usage_5hour", m) }
func (g *UsageGroup) DefaultPriority() int           { return 7 }
func (g *UsageGroup) Children() []Child {
	return []Child{
		{Key: "session_usage", Seg: &SessionUsageSegment{}, Need: NeedTranscript | NeedRateLimitMemory},
		{Key: "limit_projection", Seg: &RateLimitProjectionSegment{}},
	}
}
func (g *UsageGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// WeeklyGroup shows the rolling 7-day rate limit.
type WeeklyGroup struct{}

func (g *WeeklyGroup) Name() string                   { return "usage_weekly" }
func (g *WeeklyGroup) DefaultTitle() string           { return "" }
func (g *WeeklyGroup) DefaultIcon(m StyleMode) string { return resolveIcon("usage_weekly", m) }
func (g *WeeklyGroup) DefaultPriority() int           { return 7 }
func (g *WeeklyGroup) Children() []Child {
	return []Child{
		{Key: "weekly_usage", Seg: &WeeklyUsageSegment{}, Need: NeedTranscript | NeedRateLimitMemory},
		{Key: "limit_projection", Seg: &RateLimitProjectionSegment{Weekly: true}},
	}
}
func (g *WeeklyGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// VersionGroup shows an available Claude Code upgrade.
type VersionGroup struct{}

func (g *VersionGroup) Name() string                   { return "version" }
func (g *VersionGroup) DefaultTitle() string           { return "" }
func (g *VersionGroup) DefaultIcon(m StyleMode) string { return resolveIcon("version", m) }
func (g *VersionGroup) DefaultPriority() int           { return 5 }
func (g *VersionGroup) Children() []Child {
	return []Child{{Key: "upgrade", Seg: &UpgradeHintSegment{}, Need: NeedNpm}}
}
func (g *VersionGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// SessionGroup identifies the session.
type SessionGroup struct{}

func (g *SessionGroup) Name() string                   { return "session" }
func (g *SessionGroup) DefaultTitle() string           { return "" }
func (g *SessionGroup) DefaultIcon(m StyleMode) string { return resolveIcon("session", m) }
func (g *SessionGroup) DefaultPriority() int           { return 5 }

func (g *SessionGroup) Children() []Child {
	return []Child{
		{Key: "id", Seg: &SessionIDSegment{}},
		{Key: "name", Seg: &SessionNameSegment{}},
		{Key: "clock", Seg: &SessionClockSegment{}},
	}
}

func (g *SessionGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// SpeedGroup shows token throughput.
type SpeedGroup struct{}

func (g *SpeedGroup) Name() string                   { return "speed" }
func (g *SpeedGroup) DefaultTitle() string           { return "" }
func (g *SpeedGroup) DefaultIcon(m StyleMode) string { return resolveIcon("speed", m) }
func (g *SpeedGroup) DefaultPriority() int           { return 4 }

func (g *SpeedGroup) Children() []Child {
	return []Child{
		{Key: "input", Seg: &InputSpeedSegment{}, Need: NeedTranscript},
		{Key: "output", Seg: &OutputSpeedSegment{}, Need: NeedTranscript},
		{Key: "total", Seg: &TotalSpeedSegment{}, Need: NeedTranscript},
	}
}

func (g *SpeedGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// DiffGroup shows lines changed as "+N/-N".
type DiffGroup struct{}

func (g *DiffGroup) Name() string                   { return "diff" }
func (g *DiffGroup) DefaultTitle() string           { return "" }
func (g *DiffGroup) DefaultIcon(m StyleMode) string { return resolveIcon("diff", m) }
func (g *DiffGroup) DefaultPriority() int           { return 4 }

func (g *DiffGroup) Children() []Child {
	return []Child{
		{Key: "added", Seg: &LinesAddedSegment{}, Prefix: "+"},
		{Key: "removed", Seg: &LinesRemovedSegment{}, Prefix: "-", Glue: "/"},
	}
}

func (g *DiffGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// ActivityGroup shows cumulative session activity.
type ActivityGroup struct{}

func (g *ActivityGroup) Name() string                   { return "activity" }
func (g *ActivityGroup) DefaultTitle() string           { return "" }
func (g *ActivityGroup) DefaultIcon(m StyleMode) string { return resolveIcon("activity", m) }
func (g *ActivityGroup) DefaultPriority() int           { return 5 }

func (g *ActivityGroup) Children() []Child {
	return []Child{
		{Key: "tool_stats", Seg: &ToolStatsSegment{}, Need: NeedTranscript},
		{Key: "todo_progress", Seg: &TodoProgressSegment{}, Need: NeedTranscript},
		{Key: "skills", Seg: &SkillsSegment{}, Need: NeedTranscript},
	}
}

func (g *ActivityGroup) Render(ctx *RenderContext) *SegmentOutput {
	parts := RenderChildren(ctx, g.Name(), g.Children())
	if len(parts) == 0 {
		return nil
	}
	return &SegmentOutput{Primary: strings.Join(parts, "  "), IsVariable: true, MinWidth: 15}
}

// LiveGroup shows what is executing right now.
type LiveGroup struct{}

func (g *LiveGroup) Name() string                   { return "live" }
func (g *LiveGroup) DefaultTitle() string           { return "" }
func (g *LiveGroup) DefaultIcon(m StyleMode) string { return resolveIcon("live", m) }
func (g *LiveGroup) DefaultPriority() int           { return 4 }

func (g *LiveGroup) Children() []Child {
	return []Child{
		{Key: "tool_active", Seg: &ToolActiveSegment{}, Need: NeedTranscript},
		{Key: "subagents", Seg: &SubagentsSegment{}, Need: NeedSubagents},
	}
}

func (g *LiveGroup) Render(ctx *RenderContext) *SegmentOutput {
	parts := RenderChildren(ctx, g.Name(), g.Children())
	if len(parts) == 0 {
		return nil
	}
	return &SegmentOutput{Primary: strings.Join(parts, " · "), IsVariable: true, MinWidth: 12}
}

// CWDGroup shows the working directory.
type CWDGroup struct{}

func (g *CWDGroup) Name() string                   { return "cwd" }
func (g *CWDGroup) DefaultTitle() string           { return "" }
func (g *CWDGroup) DefaultIcon(m StyleMode) string { return resolveIcon("cwd", m) }
func (g *CWDGroup) DefaultPriority() int           { return 4 }
func (g *CWDGroup) Children() []Child              { return []Child{{Key: "cwd", Seg: &CWDSegment{}}} }
func (g *CWDGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// EnvGroup shows editor and machine state.
type EnvGroup struct{}

func (g *EnvGroup) Name() string                   { return "env" }
func (g *EnvGroup) DefaultTitle() string           { return "" }
func (g *EnvGroup) DefaultIcon(m StyleMode) string { return resolveIcon("env", m) }
func (g *EnvGroup) DefaultPriority() int           { return 4 }

func (g *EnvGroup) Children() []Child {
	return []Child{
		{Key: "vim_mode", Seg: &VimModeSegment{}},
		{Key: "permission_mode", Seg: &PermissionModeSegment{}, Need: NeedTranscript},
		{Key: "output_style", Seg: &OutputStyleSegment{}},
		{Key: "terminal_width", Seg: &TerminalWidthSegment{}},
		{Key: "memory_usage", Seg: &MemoryUsageSegment{}, Need: NeedMemory},
	}
}

func (g *EnvGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// ClockGroup shows the wall clock.
type ClockGroup struct{}

func (g *ClockGroup) Name() string                   { return "clock" }
func (g *ClockGroup) DefaultTitle() string           { return "" }
func (g *ClockGroup) DefaultIcon(m StyleMode) string { return resolveIcon("clock", m) }
func (g *ClockGroup) DefaultPriority() int           { return 3 }
func (g *ClockGroup) Children() []Child              { return []Child{{Key: "clock", Seg: &ClockSegment{}}} }
func (g *ClockGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}

// PRGroup shows the open pull request for the current branch. Claude Code
// discovers it and hands it over in the payload, so this costs no subprocess.
type PRGroup struct{}

func (g *PRGroup) Name() string                   { return "pr" }
func (g *PRGroup) DefaultTitle() string           { return "" }
func (g *PRGroup) DefaultIcon(m StyleMode) string { return resolveIcon("pr", m) }
func (g *PRGroup) DefaultPriority() int           { return 5 }

func (g *PRGroup) Children() []Child {
	return []Child{
		{Key: "number", Seg: &PRNumberSegment{}},
		{Key: "review", Seg: &PRReviewSegment{}},
	}
}

func (g *PRGroup) Render(ctx *RenderContext) *SegmentOutput {
	parts := RenderChildren(ctx, g.Name(), g.Children())
	if len(parts) == 0 {
		return nil
	}
	out := &SegmentOutput{Primary: strings.Join(parts, " ")}
	// The review state colours the whole cell, which is the point of showing
	// it: the badge should read as good or bad news at a glance.
	if !ctx.IsDisabled(g.Name(), "review") {
		if review := (&PRReviewSegment{}).Render(ctx); review != nil {
			out.Color = review.Color
		}
	}
	return out
}

// RepoGroup identifies the repository from the origin remote, which Claude
// Code parses for us — an alternative to cwd for people who work across forks.
type RepoGroup struct{}

func (g *RepoGroup) Name() string                   { return "repo" }
func (g *RepoGroup) DefaultTitle() string           { return "" }
func (g *RepoGroup) DefaultIcon(m StyleMode) string { return resolveIcon("repo", m) }
func (g *RepoGroup) DefaultPriority() int           { return 4 }
func (g *RepoGroup) Children() []Child {
	return []Child{{Key: "repo", Seg: &RepoSegment{}}}
}
func (g *RepoGroup) Render(ctx *RenderContext) *SegmentOutput {
	return JoinChildren(ctx, g.Name(), g.Children())
}
