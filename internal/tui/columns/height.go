package columns

import "charm.land/bubbles/v2/table"

// WithHeight sets t to height lines, its header included, and returns it.
// The table keeps its scroll offset when its height changes, which can
// leave the cursor row off screen and blank lines under the rows; after a
// change the cursor is placed again from the top, through the table's own
// scrolling. The same height leaves the scroll as it was, and an empty
// table its cursor: moving it there would leave it at -1.
func WithHeight(t table.Model, height int) table.Model {
	before := t.Height()
	t.SetHeight(height)
	cursor := t.Cursor()
	if t.Height() == before || cursor < 0 || len(t.Rows()) == 0 {
		return t
	}
	t.GotoTop()
	t.MoveDown(cursor)
	return t
}
