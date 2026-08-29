package segment

// GitWorktreeNameSegment displays the name git registered for the linked
// worktree the session is in. It fires for any linked worktree, unlike
// GitWorktreeSegment, which only sees Claude Code's own worktree sessions.
type GitWorktreeNameSegment struct{}

func (s *GitWorktreeNameSegment) Name() string { return "worktree_name" }

func (s *GitWorktreeNameSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.Stdin == nil || ctx.Stdin.Workspace == nil || ctx.Stdin.Workspace.GitWorktree == "" {
		return nil
	}
	return &SegmentOutput{Primary: ctx.Stdin.Workspace.GitWorktree}
}
