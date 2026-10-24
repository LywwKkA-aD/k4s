package dash

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
)

// slowPlugin is an exec credential plugin that takes longer than slowWall
// to hand over a token, as aws eks get-token or kubelogin can.
const slowPlugin = `#!/bin/sh
sleep 1.3
printf '{"apiVersion":"client.authentication.k8s.io/v1","kind":"ExecCredential","status":{"token":"t"}}'
`

// TestPluginTimeIsNotAPITime: the wall time that stretches the fast tier
// is the API's, not the credential plugin's that ran before the request
// went out, so a slow plugin does not read as a slow API.
func TestPluginTimeIsNotAPITime(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test plugin is a shell script")
	}
	t.Parallel()

	a := newAPIServer(t, busyK3s(fixedNow))
	plugin := filepath.Join(t.TempDir(), "slow-plugin.sh")
	if err := os.WriteFile(plugin, []byte(slowPlugin), 0o700); err != nil { //nolint:gosec // the plugin must be executable
		t.Fatal(err)
	}
	cfg := &rest.Config{Host: a.src.Host, QPS: 1000, Burst: 1000, ExecProvider: &clientcmdapi.ExecConfig{
		Command: plugin, APIVersion: "client.authentication.k8s.io/v1", InteractiveMode: clientcmdapi.NeverExecInteractiveMode,
	}}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	src, err := NewSource(&k8s.Client{Clientset: cs, RestConfig: cfg})
	if err != nil {
		t.Fatal(err)
	}
	p := Plan{Due: []Request{{Endpoint: Pods}}}
	s := NewFetcher(src).WithClock(func() time.Time { return fixedNow }).Fetch(t.Context(), p, NewSnapshot(Scope{}))
	u := s.Ledger[Pods]
	if u.State != StateOK {
		t.Fatalf("pods = %v (%v)", u.State, u.Err)
	}
	if u.Wall >= slowWall {
		t.Fatalf("pods wall = %v counts the plugin's 1.3s", u.Wall)
	}
	if MakePlan(s.PlanInput(0, true, false, watching)).Slowed {
		t.Fatal("a slow credential plugin read as a slow API")
	}
}
