package kubectltest_test

import (
	"errors"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/kubectl/kubectltest"
)

func TestCheckFooter(t *testing.T) {
	t.Parallel()

	approx := kubectl.New("logs", "-f", "-l", "app in (a,b)", "--prefix")
	approx.Approx = true
	tests := []struct {
		name string
		cmd  kubectl.Cmd
		ok   bool
	}{
		{"plain", kubectl.New("get", "pods", "-A"), true},
		{"quoted selector", kubectl.New("logs", "-f", "-l", "app=web,pod-template-hash in (7d9f)", "-n", "demo"), true},
		{"approximate", approx, true},
		{"decorated", kubectl.New("get", "pods").WithContext("it's prod").WithKubeconfig([]string{"/home/me/my configs/k3s.yaml"}), true},
		{"several kubeconfigs", kubectl.New("version").WithKubeconfig([]string{"/a b", "/c"}), true},
		{"zero", kubectl.Cmd{}, true},
		{"control character", kubectl.New("describe", "pod", "web\x1b[2J"), false},
		{"newline", kubectl.New("get", "pod", "a\nb"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := kubectltest.CheckFooter(tt.cmd)
			if tt.ok && err != nil {
				t.Fatalf("CheckFooter(%q) = %v", tt.cmd.String(), err)
			}
			if !tt.ok && !errors.Is(err, kubectltest.ErrFooter) {
				t.Fatalf("CheckFooter(%q) = %v, want ErrFooter", tt.cmd.String(), err)
			}
		})
	}
}
