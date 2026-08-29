package segment

// GitWorktreeSegment displays the worktree name and branch.
type GitWorktreeSegment struct{}

func (s *GitWorktreeSegment) Name() string { return "git_worktree" }

func (s *GitWorktreeSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.Worktree == nil {
		return nil
	}
	wt := stdin.Worktree
	if wt.Name == "" {
		return nil
	}
	text := wt.Name
	if wt.Branch != "" {
		text += " (" + wt.Branch + ")"
	}
	return &SegmentOutput{Primary: text}
}
