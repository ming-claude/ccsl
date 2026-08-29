package segment

import (
	"strings"
)

// driftColor marks a served model that is not the configured one. The fact is
// a warning regardless of which theme is active.
const driftColor = "#d29922"

// ServedModelSegment names the model that actually served the last turn, and
// only when it is not the model the session is configured with. Claude Code
// reroutes sessions silently and nothing else in the payload says so.
type ServedModelSegment struct{}

func (s *ServedModelSegment) Name() string { return "served_model" }

func (s *ServedModelSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.Transcript == nil || ctx.Transcript.ServedModel == "" {
		return nil
	}
	if ctx.Stdin == nil || ctx.Stdin.Model == nil || ctx.Stdin.Model.ID == "" {
		// Without the configured id there is nothing to call a drift.
		return nil
	}
	served := ctx.Transcript.ServedModel
	if served == baseModelID(ctx.Stdin.Model.ID) {
		return nil
	}
	return &SegmentOutput{Primary: served, Color: driftColor}
}

// baseModelID drops the long-context marker Claude Code appends to the
// configured id; the transcript records the model without it.
func baseModelID(id string) string {
	return strings.TrimSuffix(id, "[1m]")
}
