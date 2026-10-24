package top

import "testing"

// TestNoRowsText: an answer without rows says what it means for the
// scope. Pods report metrics only while they run; nodes all do once
// metrics-server has scraped them.
func TestNoRowsText(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		mode      mode
		namespace string
		want      string
	}{
		{name: "a namespace", mode: modePods, namespace: "k4s-broken", want: "no pod in k4s-broken reports metrics · only running pods do"},
		{name: "all namespaces", mode: modePods, want: "no pod reports metrics · only running pods do"},
		{name: "a namespace made inert", mode: modePods, namespace: "x\x1b]0;y\x07", want: "no pod in x reports metrics · only running pods do"},
		{name: "nodes", mode: modeNodes, namespace: "k4s-broken", want: "no node metrics yet (give metrics-server a few seconds)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := Model{mode: tc.mode, namespace: tc.namespace}
			if got := m.noRowsText(); got != tc.want {
				t.Errorf("noRowsText = %q, want %q", got, tc.want)
			}
		})
	}
}
