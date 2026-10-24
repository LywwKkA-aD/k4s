package kubectltest

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
)

// ErrFooter is wrapped by every CheckFooter error.
var ErrFooter = errors.New("footer does not paste as the command")

// CheckFooter returns nil when the line the footer draws for c (Display,
// made inert as the footer does) is what y copies (String) behind the ≈
// mark of an approximate command, and splits back under POSIX rules into
// exactly the environment assignments and argv the command runs with.
func CheckFooter(c kubectl.Cmd) error {
	shown := c.Display()
	if drawn := sanitize.Line(shown); drawn != shown {
		return fmt.Errorf("%w: the footer draws %q as %q", ErrFooter, shown, drawn)
	}
	line := shown
	if c.Approx {
		var ok bool
		if line, ok = strings.CutPrefix(shown, kubectl.ApproxMark+" "); !ok {
			return fmt.Errorf("%w: approximate %q lacks %s", ErrFooter, shown, kubectl.ApproxMark)
		}
	}
	if line != c.String() {
		return fmt.Errorf("%w: footer %q, y copies %q", ErrFooter, line, c.String())
	}
	words, err := Split(line)
	if err != nil {
		return fmt.Errorf("%w: %q: %w", ErrFooter, line, err)
	}
	if want := slices.Concat(c.Env(), c.Argv()); !slices.Equal(words, want) {
		return fmt.Errorf("%w: %q splits into %q, runs %q", ErrFooter, line, words, want)
	}
	return nil
}
