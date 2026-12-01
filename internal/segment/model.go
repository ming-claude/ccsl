package segment

import "strings"

// ModelSegment displays the model display name from stdin, folding in the
// reasoning effort level and fast mode when present.
// e.g. "Opus 4.7 (1M | xhigh | fast)", "Opus 4.7 (xhigh)" or "Opus 4.7 (1M)"
type ModelSegment struct{}

func (s *ModelSegment) Name() string         { return "model" }
func (s *ModelSegment) DefaultTitle() string { return "" }
func (s *ModelSegment) DefaultIcon(m StyleMode) string {
	return resolveIcon("model", m)
}
func (s *ModelSegment) DefaultPriority() int { return 10 }

func (s *ModelSegment) Render(ctx *RenderContext) (*SegmentOutput, error) {
	stdin := ctx.Stdin
	if stdin == nil || stdin.Model == nil {
		return nil, nil
	}
	name := stdin.Model.DisplayName
	if name == "" {
		name = stdin.Model.ID
	}
	var effort, fast string
	if stdin.Effort != nil {
		effort = stdin.Effort.Level
	}
	if stdin.FastMode {
		fast = "fast"
	}
	return &SegmentOutput{Primary: decorateModelName(name, effort, fast)}, nil
}

// decorateModelName folds tags (effort level, fast mode, ...) into the model
// name. If the name ends with a parenthesized suffix (e.g. CC's
// "Opus 4.7 (1M context)"), the literal "context" token is dropped and the
// tags are appended inside the parens, " | "-separated. Otherwise the tags are
// wrapped in a fresh pair of parens. Empty tags are skipped; with none left the
// name is returned with only the "context" trim applied.
func decorateModelName(name string, tags ...string) string {
	var parts []string
	open := strings.LastIndex(name, "(")
	if open >= 0 && strings.HasSuffix(name, ")") {
		inner := name[open+1 : len(name)-1]
		name = strings.TrimRight(name[:open], " ")

		// Drop the literal "context" token, keep the rest: "1M context" -> "1M".
		fields := strings.Fields(inner)
		kept := fields[:0]
		for _, f := range fields {
			if f != "context" {
				kept = append(kept, f)
			}
		}
		if len(kept) > 0 {
			parts = append(parts, strings.Join(kept, " "))
		}
	}
	for _, t := range tags {
		if t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) == 0 {
		return name
	}
	return name + " (" + strings.Join(parts, " | ") + ")"
}
