package segment

// SessionNameSegment displays the session name.
type SessionNameSegment struct{}

func (s *SessionNameSegment) Name() string { return "session_name" }

func (s *SessionNameSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.SessionName == "" {
		return nil
	}
	return &SegmentOutput{Primary: stdin.SessionName}
}
