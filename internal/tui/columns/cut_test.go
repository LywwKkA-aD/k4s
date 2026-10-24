package columns

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestMiddleKeepsTheEnd(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		in    string
		width int
		want  string
	}{
		{name: "fits", in: "web-1", width: 5, want: "web-1"},
		{name: "pod suffix kept", in: "nginx-59f9f966f-b6bs7", width: 17, want: "nginx-59f9…-b6bs7"},
		{name: "long pod name", in: "local-path-provisioner-77b9867795-bqjrc", width: 20, want: "local-path-pr…-bqjrc"},
		{name: "suffix longer than half", in: "a-bcdefghijklmnop", width: 9, want: "a-bc…mnop"},
		{name: "no dash", in: "abcdefghijklmnopqrstuvwxyz", width: 10, want: "abcde…wxyz"},
		{name: "one cell", in: "nginx-59f9f966f-b6bs7", width: 1, want: "…"},
		{name: "no room", in: "nginx", width: 0, want: ""},
		{name: "wide runes stay inside", in: "名前名前名前-ab", width: 7, want: "名…-ab"},
		{name: "wide rune across the cut", in: "abcd名前名", width: 8, want: "abcd…名"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := Middle(tc.in, tc.width)
			if got != tc.want {
				t.Errorf("Middle(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
			}
			if w := ansi.StringWidth(got); w > max(tc.width, 0) {
				t.Errorf("Middle(%q, %d) is %d wide", tc.in, tc.width, w)
			}
		})
	}
}

func TestEndCutsWithAnEllipsis(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in    string
		width int
		want  string
	}{
		{in: "CrashLoopBackOff", width: 16, want: "CrashLoopBackOff"},
		{in: "Init:CrashLoopBackOff", width: 16, want: "Init:CrashLoopB…"},
		{in: "Running", width: 1, want: "…"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			t.Parallel()
			if got := cut(tc.in, tc.width, CutEnd); got != tc.want {
				t.Errorf("cut(%q, %d, CutEnd) = %q, want %q", tc.in, tc.width, got, tc.want)
			}
		})
	}
}
