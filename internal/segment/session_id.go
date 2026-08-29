package segment

// SessionIDSegment displays the first 8 characters of the session ID.
type SessionIDSegment struct{}

func (s *SessionIDSegment) Name() string { return "session_id" }

func (s *SessionIDSegment) Render(ctx *RenderContext) *SegmentOutput {
	stdin := ctx.Stdin
	if stdin == nil || stdin.SessionID == "" {
		return nil
	}
	id := stdin.SessionID
	if len(id) > 8 {
		id = id[:8]
	}
	return &SegmentOutput{Primary: id}
}
