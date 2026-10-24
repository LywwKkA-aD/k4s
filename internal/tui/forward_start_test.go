package tui

import (
	"context"
	"errors"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/forwards"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// TestReviveReport: the revival of the saved forwards says how it went,
// in one status: how many came back, and the first that did not, named.
func TestReviveReport(t *testing.T) {
	t.Parallel()

	fwd := func(id, name string, local uint16) forwards.Active {
		return forwards.Active{Forward: forwards.Forward{ID: id, Namespace: "demo", Kind: "pod", Name: name, LocalPort: local, RemotePort: 80}}
	}
	one := []forwards.Active{fwd("a", "web", 8080)}
	two := []forwards.Active{fwd("a", "web", 8080), fwd("b", "api\x1b[2J", 8081)}
	cases := []struct {
		name    string
		offered []forwards.Active
		fail    string
		want    views.StatusMsg
	}{
		{name: "one", offered: one, want: views.StatusMsg{Level: status.OK, Text: "revived 1 forward · :pf shows it"}},
		{name: "two", offered: two, want: views.StatusMsg{Level: status.OK, Text: "revived 2 forwards · :pf shows them"}},
		{
			name: "one of two fails", offered: two, fail: "b",
			want: views.StatusMsg{Level: status.Error, Text: "port-forward: revived 1 of 2 forwards · pod/api · demo · 8081 → 80: local port 8081 already in use"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			revive := func(_ context.Context, id string) error {
				if id == tc.fail {
					return errors.New("local port 8081 already in use")
				}
				return nil
			}
			if got := reviveReport(revive, tc.offered); got != tc.want {
				t.Errorf("report = %#v, want %#v", got, tc.want)
			}
		})
	}
}

// TestForwardStartCmd: a start runs off the event loop and an error it
// returns reaches the status row, even one the forward's row never shows
// (an unknown or refused forward).
func TestForwardStartCmd(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
		want any
	}{
		{name: "started", want: nil},
		{
			name: "refused",
			err:  errors.New("forward pod/web is saved for another cluster"),
			want: views.StatusMsg{Level: status.Error, Text: "port-forward: forward pod/web is saved for another cluster"},
		},
		{
			name: "an error quoting cluster text",
			err:  errors.New("pod \"a\x1b]0;x\x07b\" not found"),
			want: views.StatusMsg{Level: status.Error, Text: "port-forward: pod \"ab\" not found"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var gotID string
			start := func(ctx context.Context, id string) error {
				if _, ok := ctx.Deadline(); !ok {
					t.Error("start ran without a deadline")
				}
				gotID = id
				return tc.err
			}
			if got := forwardStartCmd(start, "f1")(); got != tc.want {
				t.Errorf("msg = %#v, want %#v", got, tc.want)
			}
			if gotID != "f1" {
				t.Errorf("started %q, want f1", gotID)
			}
		})
	}
}
