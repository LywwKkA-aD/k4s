package tuitest

import (
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/async"
)

func TestIsWorkReply(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		msg  any
		want bool
	}{
		{name: "a request's reply", msg: async.Result[string]{}, want: true},
		{name: "a poller's tick", msg: async.TickMsg{}, want: false},
		{name: "a plain message", msg: "x", want: false},
		{name: "no message", msg: nil, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isWorkReply(tc.msg); got != tc.want {
				t.Errorf("isWorkReply(%T) = %v, want %v", tc.msg, got, tc.want)
			}
		})
	}
}
