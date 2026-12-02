package segment

import (
	"strings"

	"github.com/ming-claude/ccsl/internal/autocompact"
	gitpkg "github.com/ming-claude/ccsl/internal/git"
	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/npm"
	"github.com/ming-claude/ccsl/internal/ratelimit"
	"github.com/ming-claude/ccsl/internal/transcript"
)

// StyleMode represents the icon/glyph style for segment rendering.
type StyleMode string

const (
	StylePlain     StyleMode = "plain"
	StyleNerdFont  StyleMode = "nerd-font"
	StylePowerline StyleMode = "powerline"
)

// SegmentOutput holds the rendered output of a segment.
type SegmentOutput struct {
	Primary    string
	Detail     string
	IsVariable bool // can be truncated by the width budget algorithm
	MinWidth   int  // minimum display width before hiding (variable-width only)

	// Color, when set, overrides the theme's foreground for this element.
	// It exists for values that carry their own meaning — a PR badge coloured
	// by its review state — and is ignored for child segments, since a group
	// renders as a single coloured element.
	Color string
}

// RenderContext holds all data sources available to segments during rendering.
type RenderContext struct {
	Stdin      *input.StdinData
	Transcript *transcript.TranscriptData
	Git        *gitpkg.GitData
	NpmVersion *npm.VersionInfo

	// AutoCompact is the auto-compact window in force when it caps the
	// session below the model's window; nil when none applies, and the
	// payload's model window then stands.
	AutoCompact *autocompact.Window

	// RateLimitMemory is the last resets_at seen per rate-limit window
	// across runs, nil when unavailable. It tells a window that just reset
	// from one the account does not have.
	RateLimitMemory *ratelimit.Memory

	MemoryPct string // from vm_stat

	// Subagents counts the session's subagents. They live in their own files
	// beside the transcript rather than in it, so this is read separately.
	Subagents transcript.SubagentStats

	Style    StyleMode
	Disabled map[string]bool

	// TermWidth is the usable width the renderer was given, for the rare
	// segment that reports it. Zero when unknown.
	TermWidth int
}

// IsDisabled checks whether a child segment within a group is disabled.
// The key format is "group.child" (e.g., "git.branch").
func (ctx *RenderContext) IsDisabled(group, child string) bool {
	if ctx.Disabled == nil {
		return false
	}
	return ctx.Disabled[group+"."+child]
}

// Segment renders one value. Leaf segments implement only this: they are
// reached through their group, which owns the icon, title and priority.
//
// Render must tolerate every data source being nil and return nil when it has
// nothing to show, so that a missing fetch degrades to a shorter status line
// rather than a wrong one.
type Segment interface {
	Name() string
	Render(ctx *RenderContext) *SegmentOutput
}

// Group is a Segment that occupies one cell of a status line row. It carries
// the presentation metadata the renderer needs and declares its children as
// data, so that rendering, the config TUI and the registry invariants all read
// one list instead of three copies.
type Group interface {
	Segment
	DefaultTitle() string
	DefaultIcon(style StyleMode) string
	DefaultPriority() int
	Children() []Child
}

// DataNeed names an external source a segment reads. Every one of them costs
// a subprocess, a file read or a network round trip on a path that runs on
// every assistant message, so the fetch stage starts only the ones the
// configured layout actually reaches.
//
// The values are bit flags, so a child that reads two sources declares both:
// NeedTranscript | NeedRateLimitMemory.
type DataNeed uint8

// NeedNone is the zero value: a segment that reads only the payload.
const NeedNone DataNeed = 0

const (
	NeedGit DataNeed = 1 << iota
	NeedTranscript
	NeedNpm
	NeedMemory
	NeedSubagents
	// NeedAutoCompact resolves the auto-compact window from the environment,
	// up to three settings files and Claude Code's global config.
	NeedAutoCompact
	// NeedRateLimitMemory reads, and on change rewrites, the remembered
	// rate-limit resets in ccsl's cache.
	NeedRateLimitMemory
)

// Child binds a leaf segment to the key that disables it and to the way its
// text joins the rest of the group.
type Child struct {
	// Key is the child half of the "group.child" disable key.
	Key string
	Seg Segment
	// Need is the external data this child reads, if any, as a set of
	// DataNeed flags. Declaring it here rather than in the fetch stage keeps
	// the dependency next to the segment that has it, so disabling the child
	// also skips the fetch.
	Need DataNeed
	// Prefix and Suffix decorate this child's text — "+" before a line count,
	// an arrow after a token count.
	Prefix string
	Suffix string
	// WithDetail appends the segment's Detail after its Primary.
	WithDetail bool
	// Glue joins this child onto the immediately preceding one instead of
	// starting a new part — "+12" and "-3" become "+12/-3". It applies only
	// when the preceding child actually rendered, so a hidden neighbour
	// leaves this child standing on its own.
	Glue string
}

// RenderChildren renders every enabled child of a group and returns their
// texts, already joined where children asked to be glued together.
func RenderChildren(ctx *RenderContext, group string, children []Child) []string {
	parts, _ := renderChildren(ctx, group, children)
	return parts
}

// renderChildren also reports the output of the child that rendered, when
// exactly one did. That child then speaks for the whole cell, so the group can
// inherit the width behaviour and colour it asked for.
func renderChildren(ctx *RenderContext, group string, children []Child) ([]string, *SegmentOutput) {
	var parts []string
	var only *SegmentOutput
	rendered := 0
	prev := -1 // index of the child that produced the last part

	for i, c := range children {
		if ctx.IsDisabled(group, c.Key) {
			continue
		}
		out := c.Seg.Render(ctx)
		if out == nil {
			continue
		}
		rendered++
		only = out

		text := c.Prefix + out.Primary
		if c.WithDetail && out.Detail != "" {
			text += " " + out.Detail
		}
		text += c.Suffix
		if c.Glue != "" && prev == i-1 && len(parts) > 0 {
			parts[len(parts)-1] += c.Glue + text
		} else {
			parts = append(parts, text)
		}
		prev = i
	}
	if rendered != 1 {
		only = nil
	}
	return parts, only
}

// JoinChildren is the body every plain group shares: render the children,
// join them with a space, and report nothing when they all declined.
func JoinChildren(ctx *RenderContext, group string, children []Child) *SegmentOutput {
	parts, only := renderChildren(ctx, group, children)
	if len(parts) == 0 {
		return nil
	}
	out := &SegmentOutput{Primary: strings.Join(parts, " ")}
	if only != nil {
		out.IsVariable = only.IsVariable
		out.MinWidth = only.MinWidth
		out.Color = only.Color
	}
	return out
}

// IconResolver is a function that returns the default icon for a segment
// in the given style mode. It is set by the style package to break the
// import cycle between segment and style.
var IconResolver func(segmentName string, mode StyleMode) string

// resolveIcon calls IconResolver if set, otherwise returns "".
func resolveIcon(segmentName string, mode StyleMode) string {
	if IconResolver != nil {
		return IconResolver(segmentName, mode)
	}
	return ""
}

// Registry stores named groups and preserves registration order. It is the
// single source of truth for which groups exist.
type Registry struct {
	groups map[string]Group
	order  []string
}

// NewRegistry creates an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		groups: make(map[string]Group),
	}
}

// Register adds a group to the registry. If a group with the same name
// already exists, it is replaced (but the original insertion order is kept).
func (r *Registry) Register(g Group) {
	name := g.Name()
	if _, exists := r.groups[name]; !exists {
		r.order = append(r.order, name)
	}
	r.groups[name] = g
}

// Get returns the group with the given name, or nil if not found.
func (r *Registry) Get(name string) Group {
	return r.groups[name]
}

// All returns all registered groups in registration order.
func (r *Registry) All() []Group {
	out := make([]Group, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.groups[name])
	}
	return out
}

// Names returns every registered group name in registration order.
func (r *Registry) Names() []string {
	return append([]string(nil), r.order...)
}

// Needs returns the external data sources the configured layout will actually
// read, keyed by single DataNeed flag, so the fetch stage can skip the rest. A
// group that is not on any line, or a child that is switched off, contributes
// nothing.
func (r *Registry) Needs(lines [][]string, disabled map[string]bool) map[DataNeed]bool {
	needs := make(map[DataNeed]bool)
	for _, line := range lines {
		for _, name := range line {
			if disabled[name] {
				continue
			}
			g := r.Get(name)
			if g == nil {
				continue
			}
			for _, c := range g.Children() {
				if c.Need == NeedNone || disabled[name+"."+c.Key] {
					continue
				}
				for flag := DataNeed(1); flag != 0; flag <<= 1 {
					if c.Need&flag != 0 {
						needs[flag] = true
					}
				}
			}
		}
	}
	return needs
}
