package deployments_test

import (
	"fmt"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/deployments"
)

// bodyHeight is the body of an 80x24 terminal.
const bodyHeight = 18

// manyDeployments are 30 deployments in two namespaces, names short and
// long; ids are the prefixes that tell them apart, in table order.
func manyDeployments() (objs []runtime.Object, ids []string, names []string) {
	tails := []string{"web", "payments-gateway-for-the-eu-region", "api", "worker-pool-with-a-rather-long-name"}
	objs = make([]runtime.Object, 0, 32)
	objs = append(objs, tuitest.Namespace(shop), tuitest.Namespace("zone"))
	for i := range 30 {
		ns := shop
		if i >= 20 {
			ns = "zone"
		}
		name := fmt.Sprintf("d%02d-%s", i, tails[i%len(tails)])
		objs = append(objs, tuitest.Deployment(ns, name, int32(i%4), map[string]string{"app": name}, appContainer))
		ids = append(ids, fmt.Sprintf("d%02d", i))
		names = append(names, name)
	}
	return objs, ids, names
}

// TestRowsAreOneLineAtEveryWidth: from 40 to 250 columns every row is one
// screen line, the table fits the screen and the cursor row shows.
func TestRowsAreOneLineAtEveryWidth(t *testing.T) {
	t.Parallel()

	for _, ns := range []string{"", shop} {
		t.Run("namespace "+ns, func(t *testing.T) {
			t.Parallel()
			objs, ids, _ := manyDeployments()
			if ns != "" {
				ids = ids[:20]
			}
			m := deployments.New(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)), ns, deployments.WithClock(newClock()))
			m, _ = tuitest.Mount(t, m, 120, bodyHeight)
			tuitest.CheckListLayout(t, m, bodyHeight, ids)
		})
	}
}

// TestRestoredFarRowIsOnScreen: a restored row below the first screen is
// selected where it can be seen.
func TestRestoredFarRowIsOnScreen(t *testing.T) {
	t.Parallel()

	objs, ids, names := manyDeployments()
	m := deployments.New(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)), shop, deployments.WithClock(newClock()))
	v, _ := m.Restore(views.State{Selected: views.RowKey(shop, names[17]), Cursor: 17})
	m, _ = tuitest.Mount(t, v.(deployments.Model), 80, bodyHeight)
	tuitest.CheckListFrame(t, m, 80, bodyHeight, ids[:20], 17)
}
