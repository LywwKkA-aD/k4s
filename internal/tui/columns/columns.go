// Package columns lays out the tables of the list views. A column is as
// wide as the longest cell it shows, within its bounds, and the table is
// no wider than the screen as long as each column it keeps has a cell of
// room: a row is one screen line, so the cursor row is the line the table
// thinks it is.
//
// When the cells do not fit, the flexible columns (names, messages) give
// up width first, down to their minimum, then the others; when even the
// minimums do not fit, the columns that may go leave the screen, the
// least needed first, and as a last resort every column left shrinks
// toward one cell. A cell longer than its column is cut with "…".
// Only what is drawn is cut: the views keep the raw objects behind their
// rows, so every action and command still names the listed object.
package columns

import (
	"slices"

	"charm.land/bubbles/v2/table"
	"github.com/charmbracelet/x/ansi"

	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
)

// DefaultWidth lays a table out before the view knows the screen's width.
const DefaultWidth = 80

// Spec is one column of a list.
type Spec struct {
	Title string
	// Min is the narrowest the column gets before others leave the
	// screen. A column whose cells are all shorter is never padded to it.
	Min int
	// Max caps the column; 0 lets its longest cell decide.
	Max int
	// Flex marks a column that gives up width before the fixed ones, and
	// is its weight among them: one of Flex 2 keeps twice the width of
	// one of Flex 1 while both shrink. 0 is a fixed column.
	Flex int
	// Drop lets the column leave a screen too narrow for every minimum;
	// the highest Drop leaves first. 0 always stays.
	Drop int
	// Cut is how a cell too long for the column is shortened.
	Cut Cut
}

// Layout is the width of each column for one screen width; a column that
// left the screen has width 0, which a bubbles table skips.
type Layout struct {
	specs  []Spec
	widths []int
}

// Fit lays specs out on a screen width cells wide (DefaultWidth for 0)
// from rows, the cells of every row the table shows, in spec order.
func Fit(width int, specs []Spec, rows []table.Row) Layout {
	if width <= 0 {
		width = DefaultWidth
	}
	pad := styles.Table().Cell.GetHorizontalFrameSize()
	want := wants(width, specs, rows)
	shown := make([]bool, len(specs))
	for i := range shown {
		shown[i] = true
	}
	for {
		if w, ok := shrink(width, pad, specs, want, shown); ok {
			return Layout{specs: specs, widths: w}
		}
		i := nextDrop(specs, shown)
		if i < 0 {
			return Layout{specs: specs, widths: squeeze(width, pad, want, shown)}
		}
		shown = slices.Clone(shown)
		shown[i] = false
	}
}

// Widths are the column widths, 0 for a column off the screen.
func (l Layout) Widths() []int { return slices.Clone(l.widths) }

// Columns are the table's columns for this layout.
func (l Layout) Columns() []table.Column {
	cols := make([]table.Column, 0, len(l.specs))
	for i, s := range l.specs {
		cols = append(cols, table.Column{Title: s.Title, Width: l.widths[i]})
	}
	return cols
}

// Rows are rows with every cell cut to its column, in new rows of one
// cell per column: a cell past the columns would panic the table. A cell
// of a column off the screen is left as it is: the table never draws it.
func (l Layout) Rows(rows []table.Row) []table.Row {
	out := make([]table.Row, 0, len(rows))
	for _, row := range rows {
		cells := make(table.Row, len(l.widths))
		for i := range min(len(row), len(cells)) {
			cells[i] = row[i]
			if l.widths[i] > 0 {
				cells[i] = cut(row[i], l.widths[i], l.specs[i].Cut)
			}
		}
		out = append(out, cells)
	}
	return out
}

// Apply lays rows out in t for a screen width wide and returns the table:
// its columns, its rows cut to them, and its width. The cursor stays on
// its index, as with SetRows.
func Apply(t table.Model, width int, specs []Spec, rows []table.Row) table.Model {
	l := Fit(width, specs, rows)
	cols, cells := l.Columns(), l.Rows(rows)
	// The table draws its rows on each call, and a row with more cells
	// than columns panics it: the side that shrinks goes first.
	if len(cols) < len(t.Columns()) {
		t = withRows(t, cells)
		t.SetColumns(cols)
	} else {
		t.SetColumns(cols)
		t = withRows(t, cells)
	}
	styles.FitTable(&t)
	return t
}

// withRows sets rows on t. An empty table keeps its cursor at 0: rows set
// to none move it to -1, where rows set later leave it.
func withRows(t table.Model, rows []table.Row) table.Model {
	if len(rows) > 0 || len(t.Rows()) > 0 {
		t.SetRows(rows)
	}
	return t
}

// wants is what each column takes when there is room: its longest cell or
// its title, capped by Max and by the screen.
func wants(width int, specs []Spec, rows []table.Row) []int {
	want := make([]int, len(specs))
	for i, s := range specs {
		w := ansi.StringWidth(s.Title)
		for _, row := range rows {
			if i < len(row) {
				w = max(w, ansi.StringWidth(row[i]))
			}
		}
		if s.Max > 0 {
			w = min(w, s.Max)
		}
		want[i] = max(min(w, width), 1)
	}
	return want
}
