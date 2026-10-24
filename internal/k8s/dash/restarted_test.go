package dash

import (
	"fmt"
	"testing"
	"time"
)

// TestEveryRestartIsCounted: every pod restarted in the last day counts,
// and the panel keeps them, most recent first, up to the cap; the view
// decides how many it draws.
func TestEveryRestartIsCounted(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		restarted int
		kept      int
	}{
		{name: "a few", restarted: 14, kept: 14},
		{name: "past the cap", restarted: maxRestartedRows + 30, kept: maxRestartedRows},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pods := make([]podRow, 0, tt.restarted+1)
			for i := range tt.restarted {
				pods = append(pods, podRow{name: fmt.Sprintf("r-%d", i), namespace: "shop", status: "Running", ready: 1,
					readyOf: 1, readyOK: true, restarts: 2, lastRestart: fixedNow.Add(-time.Duration(i+1) * time.Minute),
					created: fixedNow.Add(-48 * time.Hour)})
			}
			old := podRow{name: "old", namespace: "shop", status: "Running", ready: 1, readyOf: 1, readyOK: true,
				restarts: 1, lastRestart: fixedNow.Add(-30 * time.Hour), created: fixedNow.Add(-48 * time.Hour)}
			p := derivePods(store{pods: append(pods, old)}, Ledger{}, Scope{}, fixedNow)
			if p.RestartedCount != tt.restarted || len(p.Restarted) != tt.kept {
				t.Fatalf("restarted count %d, kept %d; want %d and %d", p.RestartedCount, len(p.Restarted), tt.restarted, tt.kept)
			}
			if p.Restarted[0].Key.Name != "r-0" {
				t.Fatalf("first restarted row = %s, want the most recent", p.Restarted[0].Key.Name)
			}
		})
	}
}

// TestRestartedRowsAreLookedUp: restarted rows take what is left of the
// pod lookups, so a zoomed panel can place more than three of them.
func TestRestartedRowsAreLookedUp(t *testing.T) {
	t.Parallel()

	pods := make([]podRow, 0, 8)
	for i := range 8 {
		pods = append(pods, podRow{name: fmt.Sprintf("r-%d", i), status: "Running", ready: 1, readyOf: 1, readyOK: true,
			restarts: 1, lastRestart: fixedNow.Add(-time.Hour), created: fixedNow.Add(-48 * time.Hour)})
	}
	if got := len(podWants(store{pods: pods}, fixedNow)); got != 8 {
		t.Fatalf("wanted %d lookups, want one per restarted row", got)
	}
}
