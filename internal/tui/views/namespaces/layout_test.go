package namespaces_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/LywwKkA-aD/k4s/internal/tui/async/asynctest"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/namespaces"
)

// bodyHeight is the body of an 80x24 terminal.
const bodyHeight = 18

// TestRowsAreOneLineAtEveryWidth: from 40 to 250 columns every namespace
// is one screen line, the table fits the screen and the cursor row shows.
func TestRowsAreOneLineAtEveryWidth(t *testing.T) {
	t.Parallel()

	objs := make([]runtime.Object, 0, 30)
	ids := make([]string, 0, 31)
	ids = append(ids, allRow)
	for i := range 30 {
		tail := []string{"dev", "payments-gateway-for-the-eu-region-" + strings.Repeat("x", 20), "prod"}[i%3]
		objs = append(objs, tuitest.Namespace(fmt.Sprintf("ns%02d-%s", i, tail)))
		ids = append(ids, fmt.Sprintf("ns%02d", i))
	}
	m, _ := fresh(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)))
	m, _ = tuitest.Mount(t, m, 120, bodyHeight)
	tuitest.CheckListLayout(t, m, bodyHeight, ids)
}

// TestAgeIsRelative: AGE counts back from now, as kubectl and the other
// lists print it, not the creation date.
func TestAgeIsRelative(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 24, 20, 41, 0, 0, time.UTC)
	ns := tuitest.Namespace(tuitest.NamespaceDemo)
	ns.CreationTimestamp = metav1.NewTime(now.Add(-(3*24 + 20) * time.Hour))
	m := namespaces.New(tuitest.NewFakeClient(t, tuitest.WithObjects(ns)),
		namespaces.WithClock(asynctest.NewClock(now)), namespaces.WithNow(func() time.Time { return now }))
	m, _ = tuitest.Mount(t, m, 80, bodyHeight)
	var row string
	for _, l := range strings.Split(tuitest.Screen(m), "\n") {
		if strings.Contains(l, tuitest.NamespaceDemo) {
			row = strings.Join(strings.Fields(l), " ")
		}
	}
	if want := tuitest.NamespaceDemo + " Active 3d20h"; row != want {
		t.Errorf("row = %q, want %q", row, want)
	}
}

// TestCursorStartsOnTheCurrentNamespace: a fresh view puts the cursor on
// the namespace the session is in, on screen however far down it is; in
// every namespace it stays on <all>, and a restored row wins.
func TestCursorStartsOnTheCurrentNamespace(t *testing.T) {
	t.Parallel()

	objs := make([]runtime.Object, 0, 30)
	ids := make([]string, 0, 31)
	ids = append(ids, allRow)
	for i := range 30 {
		objs = append(objs, tuitest.Namespace(fmt.Sprintf("ns%02d", i)))
		ids = append(ids, fmt.Sprintf("ns%02d", i))
	}
	cases := []struct {
		name    string
		current string
		restore *views.State
		want    int
	}{
		{name: "near the top", current: "ns02", want: 3},
		{name: "below the first screen", current: "ns25", want: 26},
		{name: "every namespace", current: "", want: 0},
		{name: "gone", current: "nope", want: 0},
		{name: "a restored row wins", current: "ns25", restore: &views.State{Selected: "ns04", Cursor: 5}, want: 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			clk := asynctest.NewClock(time.Time{})
			var v views.View = namespaces.New(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)),
				namespaces.WithClock(clk), namespaces.WithCurrent(tc.current))
			if tc.restore != nil {
				v, _ = v.(namespaces.Model).Restore(*tc.restore)
			}
			m, _ := tuitest.Mount(t, v.(namespaces.Model), 80, bodyHeight)
			tuitest.CheckListFrame(t, m, 80, bodyHeight, ids, tc.want)
		})
	}
}
