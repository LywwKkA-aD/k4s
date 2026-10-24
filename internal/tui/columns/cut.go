package columns

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Cut is how a cell too long for its column is shortened.
type Cut int

const (
	// CutEnd keeps the start of a long cell: "Init:CrashLoopB…".
	CutEnd Cut = iota
	// CutMiddle keeps both ends of a long cell, "nginx-59f9…-b6bs7": generated
	// names (pods of one ReplicaSet, contexts of one account) differ at the
	// end, and an end cut would draw them alike.
	CutMiddle
)

const ellipsis = "…"

// cut shortens s to width cells the way c says; s fitting is s.
func cut(s string, width int, c Cut) string {
	if c == CutMiddle {
		return Middle(s, width)
	}
	return ansi.Truncate(s, max(width, 0), ellipsis)
}

// Middle shortens s to width cells by cutting out its middle. It keeps the
// last dash-separated part whole when that takes at most half the room (the
// "-b6bs7" of a pod name), else the last half of the room.
func Middle(s string, width int) string {
	n := ansi.StringWidth(s)
	if n <= width {
		return s
	}
	if width <= 1 {
		return ansi.Truncate(s, max(width, 0), ellipsis)
	}
	keep := width - 1
	tail := tailWidth(s, keep)
	return ansi.Truncate(s, keep-tail, "") + ellipsis + lastCells(s, n, tail)
}

// lastCells is the end of s, n cells wide, that fits in w cells: a wide
// rune across the edge is left out.
func lastCells(s string, n, w int) string {
	from := n - w
	out := ansi.TruncateLeft(s, from, "")
	for ansi.StringWidth(out) > w {
		from++
		out = ansi.TruncateLeft(s, from, "")
	}
	return out
}

// tailWidth is how many cells of the end of s a middle cut of keep cells
// keeps.
func tailWidth(s string, keep int) int {
	half := keep / 2
	if i := strings.LastIndexByte(s, '-'); i > 0 {
		if t := ansi.StringWidth(s[i:]); t <= half {
			return t
		}
	}
	return half
}
