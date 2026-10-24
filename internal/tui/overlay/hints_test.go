package overlay_test

import (
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/tui/overlay"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// labels renders bindings as the footer does: "key desc".
func labels(bs []key.Binding) string {
	out := make([]string, 0, len(bs))
	for _, b := range bs {
		out = append(out, b.Help().Key+" "+b.Help().Desc)
	}
	return strings.Join(out, " · ")
}

// TestPopupsNameTheirKeys: every popup lists the keys it takes, for the
// footer's hint row while it has the keyboard; the command bar sits in
// that row and needs none.
func TestPopupsNameTheirKeys(t *testing.T) {
	t.Parallel()

	now := func() time.Time { return time.Time{} }
	cases := []struct {
		name string
		o    overlay.Overlay
		want string
	}{
		{name: "tail", o: overlay.NewTail(views.TailPromptRequestMsg{Pods: []string{"p"}}), want: "enter run · esc cancel"},
		{name: "container", o: overlay.NewContainer(views.ContainerPromptRequestMsg{Pods: []string{"p"}, Containers: []string{"a", "b"}}), want: "↑↓ choose · 1-9 pick · enter pick · esc cancel"},
		{name: "port", o: overlay.NewForward(views.ForwardRequestMsg{Kind: "pod", Name: "p"}, nil), want: "enter start · esc cancel"},
		{name: "restore", o: overlay.NewRestore([]string{"pod/p · demo · 19000 → 80"}, now), want: "enter revive all · n/esc skip"},
		{name: "login", o: overlay.NewLogin("eks", kubectl.New("version"), nil, nil, now), want: "enter log in · n/esc skip"},
		{name: "help", o: overlay.NewHelp(overlay.HelpPage{}, key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help"))), want: "esc/? close"},
		{name: "help without keys of its own", o: overlay.NewHelp(overlay.HelpPage{}), want: "esc close"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			hints, ok := overlay.HintsOf(tc.o)
			if got := labels(hints); !ok || got != tc.want {
				t.Errorf("HintsOf = %q, %v; want %q", got, ok, tc.want)
			}
		})
	}
	if hints, ok := overlay.HintsOf(overlay.NewCommand()); ok || len(hints) != 0 {
		t.Errorf("command bar hints = %q, want none", labels(hints))
	}
}
