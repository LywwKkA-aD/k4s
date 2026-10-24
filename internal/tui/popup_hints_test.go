package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// TestPopupHintsReplaceTheViews: while a popup has the keyboard, the hint
// row lists its keys, not those of the view underneath, which do nothing
// until it closes.
func TestPopupHintsReplaceTheViews(t *testing.T) {
	t.Parallel()

	demo := tuitest.NamespaceDemo
	cases := []struct {
		name string
		open tea.Msg
		want string
	}{
		{
			name: "tail prompt",
			open: views.TailPromptRequestMsg{Namespace: demo, Pods: []string{tuitest.PodWeb1}, Container: tuitest.ContainerNginx},
			want: "enter run  ·  esc cancel",
		},
		{
			name: "container picker",
			open: views.ContainerPromptRequestMsg{Namespace: demo, Pods: []string{tuitest.PodMulti}, Containers: []string{tuitest.ContainerApp, tuitest.ContainerSidecar}, NextKind: "logs"},
			want: "↑↓ choose  ·  1-9 pick  ·  enter pick  ·  esc cancel  ·  y copy",
		},
		{
			name: "port prompt",
			open: views.ForwardRequestMsg{Kind: "pod", Namespace: demo, Name: tuitest.PodWeb1},
			want: "enter start  ·  esc cancel",
		},
		{
			name: "help",
			open: tuitest.Press("?"),
			want: "esc/?/q close",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, _ := tuitest.Drive(t, started(t, tuitest.NewFakeClient(t)), tc.open)
			hints := strings.TrimSpace(hintsRow(m))
			if hints != tc.want {
				t.Errorf("hint row = %q, want %q", hints, tc.want)
			}
			m, _ = tuitest.Drive(t, m, tuitest.Esc())
			if hints := hintsRow(m); !strings.Contains(hints, "tab/0-7 panel") {
				t.Errorf("hint row after the popup closed = %q, want the view's back", hints)
			}
		})
	}
}
