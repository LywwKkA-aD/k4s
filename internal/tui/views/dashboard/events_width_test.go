package dashboard_test

import (
	"strings"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/k8s/dash"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// longPull is a warning about a pod with a long name and a long message.
const longPull = "Back-off pulling image registry.example.com/team/very-long-image-name:v1.2.3-rc.4"

// TestEventsShareTheirWidth: a long object name does not pad OBJECT across
// the panel while MESSAGE is cut short, or dropped: past half of the room
// they share, the object's name is cut instead, and its namespace stays.
func TestEventsShareTheirWidth(t *testing.T) {
	t.Parallel()

	base := func() dash.Snapshot {
		s := busyK3s()
		rows := append([]dash.EventRow(nil), s.Events.Rows...)
		rows[0] = warning("pod", "k4s-broken-namespace", "helm-install-traefik-crd-with-a-long-suffix-whlq7",
			"BackOff", longPull, 7, minute, true)
		s.Events.Rows = rows
		return s
	}
	screen := tuitest.Screen(mount(t, newFeed(base), wideW, wideH))
	var line string
	for _, l := range strings.Split(screen, "\n") {
		if strings.Contains(l, "pod/helm-install") {
			line = l
		}
	}
	if !strings.Contains(line, "Back-off pulling image registry.exam") {
		t.Fatalf("the message is cut short beside a long object:\n%s", line)
	}
	if !strings.Contains(line, "pod/helm-install-trae") || !strings.Contains(line, "… · k4s-broken-namespace") {
		t.Fatalf("the long object is not cut to its share in its name:\n%s", line)
	}
}
