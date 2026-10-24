package describe_test

import (
	"strings"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/describe"
)

// loadedPod is the built-in describe of multi-0 at 100x12, its text in.
func loadedPod(t *testing.T) describe.Model {
	t.Helper()
	m, _ := tuitest.Mount(t, describe.New(tuitest.NewFakeClient(t), describe.KindPod, tuitest.NamespaceDemo, tuitest.PodMulti), 100, 12)
	return m
}

// TestSearchInDescribe: "/" searches the describe text; while the prompt
// is open the view takes every key, and Esc clears a committed search
// before it means back.
func TestSearchInDescribe(t *testing.T) {
	t.Parallel()

	m := loadedPod(t)
	m, _ = tuitest.Drive(t, m, tuitest.Press("/"))
	if !m.CapturesKeys() {
		t.Fatal("the open search prompt does not take the keys")
	}
	m, _ = tuitest.Drive(t, m, tuitest.Type("sidecar"), tuitest.Enter())
	if m.CapturesKeys() {
		t.Fatal("the prompt stayed open after Enter")
	}
	screen := tuitest.Screen(m)
	if !strings.Contains(screen, "/ sidecar") || !strings.Contains(screen, "1/") {
		t.Errorf("no search bar with a match count:\n%s", screen)
	}

	next, _, used := m.Back()
	if !used {
		t.Fatal("Esc with a search on went back instead of clearing it")
	}
	m = next.(describe.Model)
	if strings.Contains(tuitest.Screen(m), "/ sidecar") {
		t.Errorf("the search survived Esc:\n%s", tuitest.Screen(m))
	}
	if _, _, used := m.Back(); used {
		t.Error("Esc without a search did not go back")
	}
}

// TestDescribeRestoresWhereItWasLeft: the State taken on leaving brings a
// fresh describe back to the same line, search and match once its text
// is fetched again; a describe at the top without a search keeps none.
func TestDescribeRestoresWhereItWasLeft(t *testing.T) {
	t.Parallel()

	if st := loadedPod(t).State(); st != (views.State{}) {
		t.Errorf("a describe at the top keeps %+v", st)
	}
	left, _ := tuitest.Drive(t, loadedPod(t), tuitest.Press("/"), tuitest.Type("sidecar"), tuitest.Enter(), tuitest.Press("n"), tuitest.Press("G"))
	st := left.State()
	if st.Filter != "sidecar" || st.Line == 0 {
		t.Fatalf("State = %+v", st)
	}
	fresh := describe.New(tuitest.NewFakeClient(t), describe.KindPod, tuitest.NamespaceDemo, tuitest.PodMulti)
	restored, _ := fresh.Restore(st)
	back, _ := tuitest.Mount(t, restored.(describe.Model), 100, 12)
	if got, want := tuitest.Screen(back), tuitest.Screen(left); got != want {
		t.Errorf("restored:\n%s\nwant:\n%s", got, want)
	}
	if back.Title() != left.Title() {
		t.Errorf("Title = %q, want %q", back.Title(), left.Title())
	}
}

func TestDescribeSelectsItsObject(t *testing.T) {
	t.Parallel()

	var sel views.Selection = describe.New(nil, describe.KindDeployment, "shop", "api")
	ref, ok := sel.Selected()
	want := views.ResourceRef{Kind: "deployment", Namespace: "shop", Name: "api"}
	if !ok || ref != want {
		t.Errorf("Selected = %+v, %v; want %+v", ref, ok, want)
	}
}
