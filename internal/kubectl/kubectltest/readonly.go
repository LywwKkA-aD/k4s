package kubectltest

import (
	"errors"
	"fmt"
	"slices"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
)

var (
	// ErrNoCommand is returned for a zero kubectl.Cmd.
	ErrNoCommand = errors.New("no command")
	// ErrNotReadOnly is returned for a command that may change the cluster
	// or the kubeconfig, or that this package does not know to be safe.
	ErrNotReadOnly = errors.New("not a read-only command")
)

// readVerbs are the verbs whose every form only reads.
var readVerbs = []string{
	"get", "describe", "logs", "top", "events", "version", "cluster-info",
	"api-resources", "api-versions", "explain",
}

// readSubcommands are the read-only subcommands of verbs that also write.
var readSubcommands = map[string][]string{
	"auth":   {"can-i", "whoami"},
	"config": {"view", "get-contexts", "current-context", "get-clusters", "get-users"},
}

// CheckReadOnly returns nil when c can run against a cluster without
// changing it: not marked Mutating, no session flag (kubectl.CheckFlags),
// and a verb on the allow-list. The list is kept here, apart from the
// product's own, so a verb the product starts to use has to be added on
// purpose before the gate runs it.
func CheckReadOnly(c kubectl.Cmd) error {
	if c.IsZero() {
		return ErrNoCommand
	}
	if c.Mutating {
		return fmt.Errorf("%w: %s is marked mutating", ErrNotReadOnly, c.Args[0])
	}
	if err := kubectl.CheckFlags(c); err != nil {
		return fmt.Errorf("check flags: %w", err)
	}
	verb := c.Args[0]
	if slices.Contains(readVerbs, verb) {
		return nil
	}
	subs, ok := readSubcommands[verb]
	if ok && len(c.Args) > 1 && slices.Contains(subs, c.Args[1]) {
		return nil
	}
	return fmt.Errorf("%w: kubectl %s", ErrNotReadOnly, verb)
}

// streamFlags keep kubectl running until it is stopped.
var streamFlags = []string{"-f", "--follow", "--follow=true", "-w", "--watch", "--watch=true", "--watch-only", "--watch-only=true"}

// Streams reports whether c keeps running until it is stopped (logs -f,
// get --watch): the gate stops it after StreamTimeout and counts that as
// success, as `timeout 3` exiting 124 would. Words after "--" belong to a
// remote command and do not count.
func Streams(c kubectl.Cmd) bool {
	for _, a := range c.Args {
		if a == "--" {
			return false
		}
		if slices.Contains(streamFlags, a) {
			return true
		}
	}
	return false
}
