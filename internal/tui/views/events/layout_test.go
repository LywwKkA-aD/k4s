package events_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// bodyHeight is the body of an 80x24 terminal.
const bodyHeight = 18

// manyEvents are 30 events in two namespaces, newest first, about pods
// with short and long names, some repeated hundreds of times over days,
// with long messages, some in wide runes. ids are the pod suffixes that
// tell them apart, in table order: OBJECT is cut in the middle and keeps
// them.
func manyEvents() (objs []runtime.Object, ids []string) {
	mids := []string{"web", "local-path-provisioner-77b9867795", "api", strings.Repeat("x", 50)}
	for i := range 30 {
		ns := demo
		if i%2 == 1 {
			ns = "kube-system"
		}
		name := fmt.Sprintf("a%02d-%s-e%02d", i, mids[i%len(mids)], i)
		count, first := int32(1), time.Duration(i+1)*time.Minute
		if i%3 == 0 {
			count, first = 208, 51*time.Hour
		}
		msg := "Back-off restarting failed container nginx in pod " + strings.Repeat("and more words ", i%5)
		if i%4 == 1 {
			msg = strings.Repeat("コンテナの再起動に失敗しました ", 1+i%3)
		}
		objs = append(objs, ev(ns, fmt.Sprintf("ev.%02d", i), "Warning", "BackOff", msg, pod(ns, name), count, first, time.Duration(i+1)*time.Minute))
		ids = append(ids, fmt.Sprintf("-e%02d", i))
	}
	return objs, ids
}

// TestRowsAreOneLineAtEveryWidth: from 40 to 250 columns every event is
// one screen line, the table fits the screen and the cursor row shows.
func TestRowsAreOneLineAtEveryWidth(t *testing.T) {
	t.Parallel()

	for _, ns := range []string{"", demo} {
		t.Run("namespace "+ns, func(t *testing.T) {
			t.Parallel()
			objs, ids := manyEvents()
			if ns != "" {
				kept := make([]string, 0, len(ids))
				for i, id := range ids {
					if i%2 == 0 {
						kept = append(kept, id)
					}
				}
				ids = kept
			}
			m, _ := clocked(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)), ns)
			m, _ = tuitest.Mount(t, m, 120, bodyHeight)
			tuitest.CheckListLayout(t, m, bodyHeight, ids)
		})
	}
}
