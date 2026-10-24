package tui

import "sync"

// Bubble Tea asks for the frame after every message, and most messages
// change nothing on screen: a poll's tick, an unchanged answer, a key the
// view ignores. The frame is a pure function of the header, the body, the
// footer and the body's size, so when none of them changed the root hands
// back the frame it composed last instead of wrapping and padding the
// whole body again. The renderer then holds one copy of the frame, not
// two, and compares it with the last one by pointer.

// frameKey is everything the root composes a frame from.
type frameKey struct {
	header, body, footer string
	width, height        int
}

// frameMemo holds the last frame composed and its key. View is a value
// method, so the model holds this one pointer; the lock makes that safe
// wherever View runs.
type frameMemo struct {
	mu    sync.Mutex
	key   frameKey
	frame string
	ok    bool
}

// get returns the frame composed for k, if it is the last one.
func (c *frameMemo) get(k frameKey) (string, bool) {
	if c == nil {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ok || c.key != k {
		return "", false
	}
	return c.frame, true
}

// put keeps frame as the frame composed for k.
func (c *frameMemo) put(k frameKey, frame string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.key, c.frame, c.ok = k, frame, true
}
