package subagent

import (
	"fmt"
	"io"
	"strings"
	"time"

	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/render"
)

// Row is one line of our NDJSON answer. Both fields are required to be
// strings; a row the host cannot match by id is ignored, and an empty Content
// hides that row from the panel entirely.
type Row struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

const (
	// connectorSlack is the width we give back to the host. `columns` is
	// exact for a top-level row but does not subtract the tree connector a
	// nested agent draws in the gutter, and overflow is truncated.
	connectorSlack = 2

	// fallbackWidth applies when the payload reports no width. Rendering the
	// compact form of a row the host may truncate beats rendering nothing.
	fallbackWidth = 60

	// minLabelWidth is the label's claim on the row: a statistic is only
	// added once this much of what the agent is doing still fits.
	minLabelWidth = 8

	// maxNameWidth bounds the agent name so a long one cannot crowd out the
	// label behind it.
	maxNameWidth = 16

	// labelGap separates the label from the statistics, pieceGap the
	// statistics from each other. Both are ASCII, so their byte length is
	// their display width.
	labelGap = "  "
	pieceGap = " "
)

// Theme groups borrowed for the row's fields, so a decorated agent row reads
// in the same palette as the status line above it. Only the foreground is
// used: a background block would fight the panel's own dim and bold styling
// and cost two columns per field.
const (
	groupName    = "live"
	groupElapsed = "session"
	groupContext = "context"
	groupTokens  = "tokens"
	groupSpark   = "activity"
	groupModel   = "model"
)

// glyph is a status mark in both icon sets.
type glyph struct{ plain, nerd string }

// statusGlyph is the leading mark of a row, one per status the host can
// report. Powerline shares the Nerd Font set, as it does on the status line.
var statusGlyph = map[string]glyph{
	"pending":   {"-", "\uf017"}, // nf-fa-clock_o
	"running":   {">", "\uf04b"}, // nf-fa-play
	"completed": {"+", "\uf00c"}, // nf-fa-check
	"failed":    {"!", "\uf00d"}, // nf-fa-times
	"killed":    {"x", "\uf05e"}, // nf-fa-ban
}

var unknownGlyph = glyph{"?", "\uf059"} // nf-fa-question_circle

// statusColor is semantic rather than themed: a status reads by its colour
// before it reads by its glyph, and named colours follow the user's terminal
// palette.
var statusColor = map[string]string{
	"pending":   "dim",
	"running":   "cyan",
	"completed": "green",
	"failed":    "red",
	"killed":    "yellow",
}

// Budget returns the display width a row may occupy for a payload reporting
// columns.
func Budget(columns int) int {
	if columns <= 0 {
		return fallbackWidth
	}
	if w := columns - connectorSlack; w > 1 {
		return w
	}
	return 1
}

// Rows renders one row per task in the payload. Tasks the host is no longer
// showing may appear here; emitting them is harmless, since it drops any id
// that is not on screen.
func Rows(in *Input, cfg *config.Config, now time.Time) []Row {
	if in == nil {
		return nil
	}
	if cfg == nil {
		cfg = &config.Config{}
	}
	budget := Budget(in.Columns)
	rows := make([]Row, 0, len(in.Tasks))
	for i := range in.Tasks {
		t := &in.Tasks[i]
		if t.ID == "" {
			// Without an id there is no row to attach the content to.
			continue
		}
		rows = append(rows, Row{ID: t.ID, Content: renderTask(t, cfg, now, budget)})
	}
	return rows
}

// Encode writes the rows as NDJSON in a single write.
//
// A row that cannot be serialized is dropped rather than written partially: a
// line the host cannot parse costs an error-log entry, and a truncated one
// would take the rest of the answer with it.
func Encode(w io.Writer, rows []Row) error {
	var out []byte
	for _, r := range rows {
		line, err := gojson.Marshal(r)
		if err != nil {
			continue
		}
		out = append(out, line...)
		out = append(out, '\n')
	}
	if len(out) == 0 {
		return nil
	}
	_, err := w.Write(out)
	return err
}

// piece is one statistic on the right of a row, already coloured, with the
// display width it costs.
type piece struct {
	text  string
	width int
}

// renderTask lays out a single row:
//
//	<glyph> <name>: <label>  <elapsed> <ctx%> <tokens> <spark> <model> [effort]
//
// The content replaces the whole default row body, so everything the reader
// expects — the age and the token column the host would have drawn itself —
// has to be here. Statistics are added left to right while they fit and the
// label takes whatever is left, which makes the drop order their priority.
func renderTask(t *Task, cfg *config.Config, now time.Time, budget int) string {
	glyph := glyphFor(t.Status, cfg.Style)
	head := render.Colorize(glyph, colorForStatus(t.Status))
	used := render.DisplayWidth(glyph) + 1

	label, name := labelAndName(t)

	prefix := ""
	if name != "" {
		short := render.Truncate(name, maxNameWidth)
		cost := render.DisplayWidth(short) + 2 // ": "
		if used+cost+minLabelWidth <= budget {
			prefix = render.Colorize(short, cfg.ColorFor(groupName).Fg) + ": "
			used += cost
		}
	}

	avail := budget - used
	if avail < 1 {
		return render.Truncate(head+" "+prefix, budget)
	}

	free := avail - min(render.DisplayWidth(label), minLabelWidth)
	var kept []piece
	spent := 0
	for _, p := range statistics(t, cfg, now) {
		gap := len(pieceGap)
		if len(kept) == 0 {
			gap = len(labelGap)
		}
		if spent+gap+p.width <= free {
			kept = append(kept, p)
			spent += gap + p.width
		}
	}

	var b strings.Builder
	b.WriteString(head)
	b.WriteString(" ")
	b.WriteString(prefix)
	b.WriteString(render.Truncate(label, avail-spent))
	for i, p := range kept {
		if i == 0 {
			b.WriteString(labelGap)
		} else {
			b.WriteString(pieceGap)
		}
		b.WriteString(p.text)
	}
	// The layout above keeps the row inside the budget; this is the guarantee
	// that a miscount cannot reach the panel as a wrapped or clipped row.
	return render.Truncate(b.String(), budget)
}

// statistics builds the row's right-hand side in priority order.
func statistics(t *Task, cfg *config.Config, now time.Time) []piece {
	var out []piece
	add := func(text, group string) {
		if text == "" {
			return
		}
		out = append(out, piece{
			text:  render.Colorize(text, cfg.ColorFor(group).Fg),
			width: render.DisplayWidth(text),
		})
	}

	if t.StartTime > 0 {
		add(formatElapsed(now.Sub(time.UnixMilli(t.StartTime))), groupElapsed)
	}
	if t.ContextWindowSize > 0 && t.TokenCount > 0 {
		add(fmt.Sprintf("%d%%", percent(t.TokenCount, t.ContextWindowSize)), groupContext)
	}
	if t.TokenCount > 0 {
		add(formatTokens(t.TokenCount), groupTokens)
	}
	add(sparkline(t.TokenSamples), groupSpark)
	add(shortModel(t.Model), groupModel)
	if e := t.Effort.String(); e != "" {
		// Bracketed so a numeric budget cannot read as another token count.
		add("["+e+"]", groupModel)
	}
	return out
}

// labelAndName picks what the row says about the agent. The label is the live
// progress summary and carries the most; the registered name leads it when
// there is one, since that is what SendMessage addresses. A name is never
// shown twice when it is all we have.
func labelAndName(t *Task) (label, name string) {
	label, name = t.Label, t.Name
	if label == "" {
		label = t.Description
	}
	if label == "" {
		label, name = name, ""
	}
	if label == "" {
		label = "agent"
	}
	return label, name
}

func glyphFor(status, styleMode string) string {
	g, ok := statusGlyph[status]
	if !ok {
		g = unknownGlyph
	}
	if styleMode == "plain" {
		return g.plain
	}
	return g.nerd
}

func colorForStatus(status string) string {
	if c, ok := statusColor[status]; ok {
		return c
	}
	return "dim"
}
