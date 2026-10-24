package tui_test

import (
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// TestNamespacesOpenOnTheCurrentOne: :ns lists the namespaces with the
// cursor on the one the session is in, so Enter keeps it; in every
// namespace the cursor is on <all>.
func TestNamespacesOpenOnTheCurrentOne(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		scope string
		want  string
	}{
		{name: "one namespace", scope: "ns demo", want: tuitest.NamespaceDemo},
		{name: "every namespace", scope: "ns -A", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, _ := tuitest.Drive(t, started(t, tuitest.NewFakeClient(t)), then(colon("pods"), colon(tc.scope), colon("ns"))...)
			requireView(t, m, "namespaces")
			_, out := tuitest.Drive(t, m, tuitest.Enter())
			got, ok := tuitest.Find[views.NamespaceSelectedMsg](out)
			if !ok || got.Namespace != tc.want {
				t.Errorf("Enter selected %+v (%v), want namespace %q", got, ok, tc.want)
			}
		})
	}
}
