package segment

// permissionModeLabels shortens the modes worth showing. "default" is absent
// on purpose: it is the ordinary state and costs width to announce.
var permissionModeLabels = map[string]string{
	"plan":              "plan",
	"acceptEdits":       "accept",
	"bypassPermissions": "bypass",
	"auto":              "auto",
	"dontAsk":           "dont-ask",
}

// PermissionModeSegment shows the session's permission mode. The status line
// payload does not carry it; the transcript's user entries do.
type PermissionModeSegment struct{}

func (s *PermissionModeSegment) Name() string { return "permission_mode" }

func (s *PermissionModeSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.Transcript == nil {
		return nil
	}
	mode := ctx.Transcript.PermissionMode
	if mode == "" || mode == "default" {
		return nil
	}
	if label, ok := permissionModeLabels[mode]; ok {
		return &SegmentOutput{Primary: label}
	}
	// A mode we have no label for is still true; show it as Claude Code wrote it.
	return &SegmentOutput{Primary: mode}
}
