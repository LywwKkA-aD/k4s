package kubectltest_test

import (
	"bytes"
	"errors"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/kubectl/kubectltest"
)

func TestSplit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
		want []string
	}{
		{"bare words", "kubectl get pods -A", []string{"kubectl", "get", "pods", "-A"}},
		{"runs of blanks", " kubectl \t get  pods ", []string{"kubectl", "get", "pods"}},
		{"empty line", "", nil},
		{"single quotes", "kubectl logs -l 'app in (a,b)'", []string{"kubectl", "logs", "-l", "app in (a,b)"}},
		{"empty single quotes", "kubectl ''", []string{"kubectl", ""}},
		{"adjacent quoted parts join", `'it'\''s'`, []string{"it's"}},
		{"assignment with quoted value", "KUBECONFIG='/a b:/c' kubectl version", []string{"KUBECONFIG=/a b:/c", "kubectl", "version"}},
		{"double quotes", `"two words" "say \"hi\"" "back\\slash"`, []string{"two words", `say "hi"`, `back\slash`}},
		{"double quotes keep other backslashes", `"a\b"`, []string{`a\b`}},
		{"backslash outside quotes", `two\ words \$HOME`, []string{"two words", "$HOME"}},
		{"bare set", "user@cluster:prod,eu+1%=x ./a_b-c", []string{"user@cluster:prod,eu+1%=x", "./a_b-c"}},
		{"glob and expansion inside quotes", "'*' '$(id)' '#c' '~/k' '=ls'", []string{"*", "$(id)", "#c", "~/k", "=ls"}},
		{"unicode inside quotes", "'ünïcödé'", []string{"ünïcödé"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := kubectltest.Split(tt.line)
			if err != nil {
				t.Fatalf("Split(%q): %v", tt.line, err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Split(%q) = %q, want %q", tt.line, got, tt.want)
			}
		})
	}
}

// TestSplitRefuses lists what a shell would read differently from the
// words it looks like: such a footer does not paste as one argv.
func TestSplitRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line string
	}{
		{"unterminated single quote", "kubectl 'get"},
		{"unterminated double quote", `kubectl "get`},
		{"trailing backslash", `kubectl get\`},
		{"expansion", "kubectl get $HOME"},
		{"expansion in double quotes", `kubectl get "$HOME"`},
		{"command substitution in double quotes", "kubectl get \"`id`\""},
		{"history expansion in double quotes", `kubectl get "!app"`},
		{"command substitution", "kubectl get `id`"},
		{"glob star", "kubectl get pod-*"},
		{"glob question", "kubectl get pod-?"},
		{"glob class", "kubectl get [ab]"},
		{"brace expansion", "kubectl get {a,b}"},
		{"comment", "kubectl get #pods"},
		{"tilde", "kubectl --kubeconfig ~/kube"},
		{"zsh equals expansion", "kubectl =ls"},
		{"history expansion", "kubectl get !app"},
		{"pipe", "kubectl get pods|sh"},
		{"sequence", "kubectl get pods;id"},
		{"background", "kubectl get pods&"},
		{"redirect", "kubectl get pods>x"},
		{"subshell", "kubectl logs -l app in (a,b)"},
		{"newline", "kubectl get\npods"},
		{"control character", "kubectl get \x1b[2Jpods"},
		{"non-ascii outside quotes", "kubectl get ünï"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := kubectltest.Split(tt.line)
			if !errors.Is(err, kubectltest.ErrShellWord) {
				t.Errorf("Split(%q) = %q, %v; want ErrShellWord", tt.line, got, err)
			}
		})
	}
}

// corpus is what a footer word may hold; every entry must come back from
// Split(kubectl.Quote(w)) unchanged.
var corpus = []string{
	"", "plain", "app=web", "--tail=100", "app in (a,b)",
	"app=web,pod-template-hash in (7d9f8c6b5d,5c8d7b9f4)",
	"!app", "two words", "it's", `say "hi"`, "$HOME", "${KUBECONFIG}",
	"$(id)", "`id`", "*", "pod-?", "[ab]", "{a,b}", "~/kube", "#comment",
	"a;b", "a|b", "a&b", "a>b", `back\slash`, "=ls", "tab\there",
	"'", "''", "ünïcödé", "--raw=/readyz?verbose",
	"--field-selector=status.phase!=Running,status.phase!=Succeeded",
}

func TestSplitReadsQuoteBack(t *testing.T) {
	t.Parallel()

	for _, w := range corpus {
		got, err := kubectltest.Split(kubectl.Quote(w))
		if err != nil || !slices.Equal(got, []string{w}) {
			t.Errorf("Split(Quote(%q)) = %q, %v", w, got, err)
		}
	}
}

func FuzzSplitReadsQuoteBack(f *testing.F) {
	for _, w := range corpus {
		f.Add(w)
	}
	f.Fuzz(func(t *testing.T, w string) {
		got, err := kubectltest.Split("kubectl " + kubectl.Quote(w))
		if err != nil {
			t.Fatalf("Split(Quote(%q)): %v", w, err)
		}
		if !slices.Equal(got, []string{"kubectl", w}) {
			t.Fatalf("Split(Quote(%q)) = %q", w, got)
		}
	})
}

// TestSplitAgreesWithSh checks the splitter against a real sh on lines the
// test writes itself, so the gate can trust it on lines from the cluster
// without handing those to a shell.
func TestSplitAgreesWithSh(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("POSIX shells only")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh on PATH")
	}
	words := make([]string, 0, len(corpus))
	for _, w := range corpus {
		words = append(words, kubectl.Quote(w))
	}
	lines := []string{
		strings.Join(words, " "),
		`"two words" "say \"hi\"" "back\\slash" two\ words \$HOME 'it'\''s'`,
		"KUBECONFIG='/a b:/c' kubectl version",
	}
	for _, line := range lines {
		want := shSplit(t, line)
		got, err := kubectltest.Split(line)
		if err != nil {
			t.Fatalf("Split(%q): %v", line, err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("Split(%q)\n= %q\nsh reads %q", line, got, want)
		}
	}
}

func shSplit(t *testing.T, line string) []string {
	t.Helper()
	script := `set -- ` + line + `; for w in "$@"; do printf '%s\000' "$w"; done`
	out, err := exec.Command("sh", "-c", script).Output() //nolint:gosec // the test's own fixed lines
	if err != nil {
		t.Fatalf("sh -c %q: %v", script, err)
	}
	parts := bytes.Split(out, []byte{0})
	words := make([]string, 0, len(parts))
	for _, p := range parts[:len(parts)-1] {
		words = append(words, string(p))
	}
	return words
}
