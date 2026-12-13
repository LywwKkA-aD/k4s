package styles

import "testing"

// TestSetCursorBlink: not parallel, since it flips the package's setting
// for every text input built while it runs.
func TestSetCursorBlink(t *testing.T) {
	t.Cleanup(func() { SetCursorBlink(true) })

	if !TextInput().Cursor.Blink {
		t.Fatal("the cursor must blink by default")
	}
	SetCursorBlink(false)
	if TextInput().Cursor.Blink {
		t.Fatal("SetCursorBlink(false) left the cursor blinking")
	}
}
