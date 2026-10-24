package kubectltest_test

import (
	"fmt"
	"os"
	"slices"
	"testing"
)

// The test binary doubles as a kubectl that knows one missing object: a
// gate passes --kubeconfig first, which no test run does.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "--kubeconfig" {
		os.Exit(fakeKubectl(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakeKubectl answers NotFound for the object "gone" and succeeds for
// anything else.
func fakeKubectl(args []string) int {
	if slices.Contains(args, "gone") {
		fmt.Fprintln(os.Stderr, `Error from server (NotFound): pods "gone" not found`)
		return 1
	}
	return 0
}

// self stands this test binary in for kubectl.
func self(t *testing.T) func(string) (string, error) {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatalf("find test binary: %v", err)
	}
	return func(string) (string, error) { return path, nil }
}
