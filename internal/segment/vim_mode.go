package segment

// VimModeSegment displays the current Vim mode.
type VimModeSegment struct{}

func (s *VimModeSegment) Name() string { return "vim_mode" }

func (s *VimModeSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.Vim == nil {
		return nil
	}
	if stdin.Vim.Mode == "" {
		return nil
	}
	return &SegmentOutput{Primary: stdin.Vim.Mode}
}
