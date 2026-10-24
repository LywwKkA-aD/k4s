package columns

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/table"
	"github.com/charmbracelet/x/ansi"

	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
)

// TestWithHeightKeepsTheCursorRowOnScreen: a table that grows or shrinks
// under its cursor shows the cursor row and every row the body holds.
func TestWithHeightKeepsTheCursorRowOnScreen(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		rows          int
		cursor        int
		from, to      int
		wantFirstRow  int
		wantShownRows int
	}{
		{name: "grows until every row fits", rows: 15, cursor: 14, from: 9, to: 18, wantFirstRow: 0, wantShownRows: 15},
		{name: "grows on a long list", rows: 40, cursor: 39, from: 9, to: 18, wantFirstRow: 24, wantShownRows: 16},
		{name: "shrinks", rows: 40, cursor: 20, from: 18, to: 9, wantFirstRow: 14, wantShownRows: 7},
		{name: "same height keeps the scroll", rows: 40, cursor: 3, from: 18, to: 18, wantFirstRow: 0, wantShownRows: 16},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rows := make([]table.Row, 0, tc.rows)
			for i := range tc.rows {
				rows = append(rows, table.Row{fmt.Sprintf("r%02d", i)})
			}
			tbl := table.New(table.WithFocused(true), table.WithStyles(styles.Table()))
			tbl = Apply(tbl, 40, []Spec{{Title: "NAME"}}, rows)
			tbl = WithHeight(tbl, tc.from)
			tbl.MoveDown(tc.cursor)
			tbl = WithHeight(tbl, tc.to)
			shown := shownRows(tbl.View())
			if len(shown) != tc.wantShownRows || shown[0] != fmt.Sprintf("r%02d", tc.wantFirstRow) {
				t.Errorf("shows %v, want %d rows from r%02d", shown, tc.wantShownRows, tc.wantFirstRow)
			}
			if !strings.Contains(strings.Join(shown, " "), fmt.Sprintf("r%02d", tc.cursor)) {
				t.Errorf("the cursor row r%02d is off screen: %v", tc.cursor, shown)
			}
		})
	}
}

// TestWithHeightLeavesAnEmptyTableOnItsFirstRow: a table sized before its
// rows arrive keeps its cursor at 0, where rows set later find it.
func TestWithHeightLeavesAnEmptyTableOnItsFirstRow(t *testing.T) {
	t.Parallel()

	tbl := WithHeight(table.New(table.WithFocused(true), table.WithHeight(20)), 10)
	tbl = Apply(tbl, 40, []Spec{{Title: "NAME"}}, []table.Row{{"a"}, {"b"}})
	if got := tbl.Cursor(); got != 0 {
		t.Errorf("cursor = %d, want 0", got)
	}
}

// shownRows are the rows a table view draws under its header.
func shownRows(view string) []string {
	lines := strings.Split(ansi.Strip(view), "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines[2:] {
		if s := strings.TrimSpace(l); s != "" {
			out = append(out, s)
		}
	}
	return out
}
