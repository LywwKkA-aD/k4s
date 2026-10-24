package dash

import "testing"

// TestTheFirstRefreshPlacesEveryRow: the first refresh that lists pods,
// and r, which forgets every lookup, place up to firstResolveCap rows, so
// a fresh screen does not read — for a namespace until the next tick.
// Later ticks place what changed, resolveCap at a time.
func TestTheFirstRefreshPlacesEveryRow(t *testing.T) {
	t.Parallel()

	answered := allFetched()
	answered[Pods].Answered = true
	tests := []struct {
		name string
		in   PlanInput
		want int
	}{
		{name: "first refresh", in: PlanInput{Watch: true, Focus: watching}, want: firstResolveCap},
		{name: "r", in: PlanInput{Now: 7 * sec, Force: true, Watch: true, Focus: watching, Ledger: answered}, want: firstResolveCap},
		{name: "a tick", in: PlanInput{Now: 5 * sec, Watch: true, Focus: watching, Ledger: answered}, want: resolveCap},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := MakePlan(tt.in).ResolveCap; got != tt.want {
				t.Fatalf("resolve cap = %d, want %d", got, tt.want)
			}
		})
	}

	a := newAPIServer(t, busyK3s(fixedNow))
	s := tickAt(t, a, NewSnapshot(Scope{}), 0)
	ws := wanted(s.st, s.Caps.K3s, fixedNow)
	if left := pending(s.st, ws, len(ws)); len(left) != 0 || len(ws) <= resolveCap {
		t.Fatalf("after the first refresh %d of %d lookups are still to do", len(left), len(ws))
	}
}
