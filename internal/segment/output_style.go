package segment

// OutputStyleSegment displays the current output style name.
type OutputStyleSegment struct{}

func (s *OutputStyleSegment) Name() string { return "output_style" }

func (s *OutputStyleSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.OutputStyle == nil {
		return nil
	}
	if stdin.OutputStyle.Name == "" {
		return nil
	}
	return &SegmentOutput{Primary: stdin.OutputStyle.Name}
}
