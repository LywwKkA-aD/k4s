package kubectltest_test

import (
	"errors"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/kubectl/kubectltest"
)

func TestCheckReadOnly(t *testing.T) {
	t.Parallel()

	mutating := kubectl.New("get", "pods")
	mutating.Mutating = true
	tests := []struct {
		name string
		cmd  kubectl.Cmd
		want error
	}{
		{"get", kubectl.New("get", "pods", "-A"), nil},
		{"get raw", kubectl.New("get", "--raw=/readyz?verbose"), nil},
		{"describe", kubectl.New("describe", "pod", "web", "-n", "demo"), nil},
		{"logs", kubectl.New("logs", "-f", "web", "--tail=100", "-n", "demo"), nil},
		{"top", kubectl.New("top", "nodes"), nil},
		{"events", kubectl.New("events", "-A", "--types=Warning"), nil},
		{"version", kubectl.New("version"), nil},
		{"cluster-info", kubectl.New("cluster-info"), nil},
		{"api-resources", kubectl.New("api-resources", "--namespaced=false"), nil},
		{"auth can-i", kubectl.New("auth", "can-i", "list", "pods", "-A"), nil},
		{"auth whoami", kubectl.New("auth", "whoami"), nil},
		{"config get-contexts", kubectl.New("config", "get-contexts"), nil},
		{"config current-context", kubectl.New("config", "current-context"), nil},
		{"zero", kubectl.Cmd{}, kubectltest.ErrNoCommand},
		{"marked mutating", mutating, kubectltest.ErrNotReadOnly},
		{"delete", kubectl.New("delete", "pod", "web"), kubectltest.ErrNotReadOnly},
		{"exec", kubectl.New("exec", "-it", "web", "--", "sh"), kubectltest.ErrNotReadOnly},
		{"port-forward", kubectl.New("port-forward", "pod/web", "8080:80"), kubectltest.ErrNotReadOnly},
		{"debug", kubectl.New("debug", "-it", "web", "--image=busybox"), kubectltest.ErrNotReadOnly},
		{"auth reconcile", kubectl.New("auth", "reconcile", "-f", "x.yaml"), kubectltest.ErrNotReadOnly},
		{"bare auth", kubectl.New("auth"), kubectltest.ErrNotReadOnly},
		{"config use-context", kubectl.New("config", "use-context", "prod"), kubectltest.ErrNotReadOnly},
		{"config set", kubectl.New("config", "set", "x", "y"), kubectltest.ErrNotReadOnly},
		{"session flag", kubectl.New("get", "pods", "--server=https://evil"), kubectl.ErrSessionFlag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := kubectltest.CheckReadOnly(tt.cmd)
			if tt.want == nil && err != nil {
				t.Fatalf("CheckReadOnly(%q) = %v, want nil", tt.cmd.String(), err)
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("CheckReadOnly(%q) = %v, want %v", tt.cmd.String(), err, tt.want)
			}
		})
	}
}

func TestStreams(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cmd  kubectl.Cmd
		want bool
	}{
		{"logs -f", kubectl.New("logs", "-f", "web"), true},
		{"logs --follow", kubectl.New("logs", "--follow", "web"), true},
		{"logs --follow=true", kubectl.New("logs", "--follow=true", "web"), true},
		{"logs --follow=false", kubectl.New("logs", "--follow=false", "web"), false},
		{"get -w", kubectl.New("get", "pods", "-w"), true},
		{"get --watch", kubectl.New("get", "pods", "--watch"), true},
		{"get --watch-only", kubectl.New("get", "pods", "--watch-only"), true},
		{"logs --previous", kubectl.New("logs", "web", "--previous"), false},
		{"after --", kubectl.New("exec", "web", "--", "tail", "-f"), false},
		{"get", kubectl.New("get", "pods"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := kubectltest.Streams(tt.cmd); got != tt.want {
				t.Errorf("Streams(%q) = %v, want %v", tt.cmd.String(), got, tt.want)
			}
		})
	}
}
