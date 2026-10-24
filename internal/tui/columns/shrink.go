package columns

// shrink fits the shown columns into width: each at its want, then the
// flexible ones give width down to their floors, then the fixed ones. ok
// is false when the floors alone are too wide.
func shrink(width, pad int, specs []Spec, want []int, shown []bool) (widths []int, ok bool) {
	w := make([]int, len(specs))
	floor := make([]int, len(specs))
	flex := make([]int, len(specs))
	fixed := make([]int, len(specs))
	room := width
	for i, s := range specs {
		if !shown[i] {
			continue
		}
		room -= pad
		w[i] = want[i]
		floor[i] = min(want[i], max(s.Min, 1))
		if s.Flex > 0 {
			flex[i] = s.Flex
		} else {
			fixed[i] = 1
		}
	}
	over := sum(w) - room
	over = give(w, floor, flex, over)
	over = give(w, floor, fixed, over)
	return w, over <= 0
}

// squeeze is the last resort when no column is left to drop: every shown
// column gives width down to one cell, the widest first.
func squeeze(width, pad int, want []int, shown []bool) []int {
	w := make([]int, len(want))
	floor := make([]int, len(want))
	weight := make([]int, len(want))
	room := width
	for i := range want {
		if !shown[i] {
			continue
		}
		room -= pad
		w[i], floor[i], weight[i] = want[i], 1, 1
	}
	give(w, floor, weight, sum(w)-room)
	return w
}

// give takes over cells from w, one at a time from the column with the
// most width per weight that is still above its floor, the leftmost on a
// tie; columns of weight 0 give nothing. It returns what it could not take.
func give(w, floor, weight []int, over int) int {
	for over > 0 {
		at := -1
		for i := range w {
			if weight[i] == 0 || w[i] <= floor[i] {
				continue
			}
			if at < 0 || w[i]*weight[at] > w[at]*weight[i] {
				at = i
			}
		}
		if at < 0 {
			return over
		}
		w[at]--
		over--
	}
	return over
}

// nextDrop is the shown column to leave the screen next, the highest Drop
// and the rightmost on a tie; -1 when none may go.
func nextDrop(specs []Spec, shown []bool) int {
	at := -1
	for i, s := range specs {
		if !shown[i] || s.Drop == 0 {
			continue
		}
		if at < 0 || s.Drop >= specs[at].Drop {
			at = i
		}
	}
	return at
}

func sum(xs []int) int {
	total := 0
	for _, x := range xs {
		total += x
	}
	return total
}
