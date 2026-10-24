package columns

import (
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/table"
	"github.com/charmbracelet/x/ansi"

	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
)

// podSpecs are the pods list's columns with all namespaces.
var podSpecs = []Spec{
	{Title: "NAMESPACE", Min: 9, Flex: 1, Drop: 1},
	{Title: "NAME", Min: 16, Flex: 2, Cut: CutMiddle},
	{Title: "READY", Min: 5, Drop: 2},
	{Title: "STATUS", Min: 7},
	{Title: "RESTARTS", Min: 8, Drop: 4},
	{Title: "AGE", Min: 5, Drop: 3},
}

var podRows = []table.Row{
	{"kube-system", "local-path-provisioner-77b9867795-bqjrc", "1/1", "Running", "3 (24h ago)", "3d21h"},
	{"k4s-broken", "init-crashloop", "0/1", "Init:CrashLoopBackOff", "136 (5m24s ago)", "3d21h"},
	{"k4s-demo", "nginx-59f9f966f-b6bs7", "1/1", "Running", "3 (24h ago)", "3d21h"},
}

func pad() int { return styles.Table().Cell.GetHorizontalFrameSize() }

// drawn is the width the table takes with widths: each shown column and
// its padding.
func drawn(widths []int) int {
	total := 0
	for _, w := range widths {
		if w > 0 {
			total += w + pad()
		}
	}
	return total
}

func TestFitSizesColumnsFromWhatTheyShow(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		width int
		specs []Spec
		rows  []table.Row
		want  []int
	}{
		{
			name:  "everything fits: each column its longest cell",
			width: 200,
			specs: podSpecs,
			rows:  podRows,
			want:  []int{11, 39, 5, 21, 15, 5},
		},
		{
			name:  "a short name is not padded to its minimum",
			width: 200,
			specs: podSpecs[1:],
			rows:  []table.Row{{"web-1", "1/1", "Running", "0", "5m"}},
			want:  []int{5, 5, 7, 8, 3},
		},
		{
			name:  "max caps a column",
			width: 200,
			specs: []Spec{{Title: "A", Max: 4}, {Title: "B"}},
			rows:  []table.Row{{"abcdefgh", "xy"}},
			want:  []int{4, 2},
		},
		{
			name:  "flexible columns give first, the heavier keeps more",
			width: 80,
			specs: podSpecs,
			rows:  podRows,
			want:  []int{9, 16, 5, 18, 15, 5},
		},
		{
			name:  "the narrowest drops columns, highest drop first",
			width: 40,
			specs: podSpecs,
			rows:  podRows,
			want:  []int{9, 16, 0, 9, 0, 0},
		},
		{
			name:  "a dropped column gives its room back",
			width: 60,
			specs: podSpecs,
			rows:  podRows,
			want:  []int{9, 16, 5, 15, 0, 5},
		},
		{
			name:  "unsized is the default width",
			width: 0,
			specs: podSpecs,
			rows:  podRows,
			want:  []int{9, 16, 5, 18, 15, 5},
		},
		{
			name:  "no rows: titles",
			width: 120,
			specs: podSpecs,
			want:  []int{9, 4, 5, 6, 8, 3},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := Fit(tc.width, tc.specs, tc.rows).Widths()
			if !slices.Equal(got, tc.want) {
				t.Errorf("Fit(%d) = %v, want %v", tc.width, got, tc.want)
			}
		})
	}
}

// TestFitNeverExceedsTheWidth: at every width a table can be drawn at,
// the columns and their padding fit, whatever the cells hold.
func TestFitNeverExceedsTheWidth(t *testing.T) {
	t.Parallel()

	long := []table.Row{{
		strings.Repeat("n", 70), strings.Repeat("x", 300), "1/1",
		"Init:CrashLoopBackOff", "999 (59m59s ago)", "365d",
	}}
	fixedOnly := []Spec{{Title: "ONE", Min: 20}, {Title: "TWO", Min: 20}, {Title: "THREE", Min: 20}}
	for width := 12; width <= 300; width++ {
		for _, tc := range []struct {
			specs []Spec
			rows  []table.Row
		}{
			{specs: podSpecs, rows: long},
			{specs: podSpecs, rows: podRows},
			{specs: fixedOnly, rows: []table.Row{{strings.Repeat("a", 40), "b", strings.Repeat("c", 90)}}},
		} {
			l := Fit(width, tc.specs, tc.rows)
			if got := drawn(l.Widths()); got > width {
				t.Fatalf("width %d: table is %d wide (%v)", width, got, l.Widths())
			}
			for _, row := range l.Rows(tc.rows) {
				for i, c := range row {
					if w := l.Widths()[i]; w > 0 && ansi.StringWidth(c) > w {
						t.Fatalf("width %d: cell %q over its column of %d", width, c, w)
					}
				}
			}
		}
	}
}

func TestRowsCutCellsAndLeaveTheirInputAlone(t *testing.T) {
	t.Parallel()

	in := []table.Row{{"k4s-demo", "nginx-59f9f966f-b6bs7", "1/1", "Init:CrashLoopBackOff", "0", "5m"}}
	keep := slices.Clone(in[0])
	l := Layout{specs: podSpecs, widths: []int{8, 17, 5, 16, 8, 3}}
	got := l.Rows(in)
	want := table.Row{"k4s-demo", "nginx-59f9…-b6bs7", "1/1", "Init:CrashLoopB…", "0", "5m"}
	if !slices.Equal(got[0], want) {
		t.Errorf("Rows = %q, want %q", got[0], want)
	}
	if !slices.Equal(in[0], keep) {
		t.Errorf("Rows changed its input: %q", in[0])
	}
}

// TestRowsHaveOneCellPerColumn: a row from another column set (a list
// that fell back from every namespace to one) can neither panic the
// table with a cell past its columns nor leave a column without a cell.
func TestRowsHaveOneCellPerColumn(t *testing.T) {
	t.Parallel()

	l := Fit(80, podSpecs[1:3], nil)
	got := l.Rows([]table.Row{{"a", "b", "c"}, {"a"}})
	want := []table.Row{{"a", "b"}, {"a", ""}}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("row %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestColumnsCarryTitlesAndDroppedOnesAreZero(t *testing.T) {
	t.Parallel()

	l := Fit(40, podSpecs, podRows)
	want := []table.Column{
		{Title: "NAMESPACE", Width: 9}, {Title: "NAME", Width: 16}, {Title: "READY", Width: 0},
		{Title: "STATUS", Width: 9}, {Title: "RESTARTS", Width: 0}, {Title: "AGE", Width: 0},
	}
	if got := l.Columns(); !slices.Equal(got, want) {
		t.Errorf("Columns = %v, want %v", got, want)
	}
}

// TestApplyDrawsNoLineWiderThanTheScreen: the table Apply lays out, the
// header included, fits the width and shows the cut cells.
func TestApplyDrawsNoLineWiderThanTheScreen(t *testing.T) {
	t.Parallel()

	for _, width := range []int{40, 60, 80, 120, 207} {
		tbl := table.New(table.WithFocused(true), table.WithHeight(10))
		tbl = Apply(tbl, width, podSpecs, podRows)
		view := ansi.Strip(tbl.View())
		for _, line := range strings.Split(view, "\n") {
			if w := ansi.StringWidth(line); w > width {
				t.Errorf("width %d: line is %d wide: %q", width, w, line)
			}
		}
		if !strings.Contains(view, "-b6bs7") {
			t.Errorf("width %d: the pod suffix is cut:\n%s", width, view)
		}
	}
}
