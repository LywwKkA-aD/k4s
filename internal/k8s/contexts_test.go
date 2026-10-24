package k8s

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestListContexts(t *testing.T) {
	t.Parallel()

	path := writeKubeconfig(t, "alpha")
	want := []Context{
		{Name: "alpha", Cluster: "c1", AuthInfo: "u1", Namespace: "team-a", Current: true},
		{Name: "beta", Cluster: "c1", AuthInfo: "u1"},
	}
	cases := []struct {
		name string
		list func() ([]Context, error)
	}{
		{name: "explicit path", list: func() ([]Context, error) { return ListContexts(path) }},
		{name: "flag source", list: func() ([]Context, error) {
			return ListContextsFrom(Source{Paths: []string{path}, Origin: OriginFlag})
		}},
		{name: "kubectl source", list: func() ([]Context, error) {
			return ListContextsFrom(Source{Paths: []string{filepath.Join(t.TempDir(), "absent"), path}})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := tc.list()
			if err != nil {
				t.Fatalf("list contexts: %v", err)
			}
			// The kubeconfig map has no order; callers sort, so the test does too.
			slices.SortFunc(got, func(a, b Context) int { return strings.Compare(a.Name, b.Name) })
			if !slices.Equal(got, want) {
				t.Fatalf("contexts = %+v, want %+v", got, want)
			}
		})
	}
}

func TestListContextsUnreadableKubeconfig(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "absent")
	_, err := ListContexts(missing)
	if err == nil || !strings.HasPrefix(err.Error(), "load kubeconfig: ") {
		t.Fatalf("err = %v, want a load kubeconfig error", err)
	}
}

func TestValidateNamespace(t *testing.T) {
	t.Parallel()

	// The status row is one line: the error says what to do in a few
	// words, not the validator's regular expression.
	const chars = ": use lowercase letters, digits and '-'"
	cases := []struct {
		name string
		ok   bool
		want string
	}{
		{name: "default", ok: true},
		{name: "k4s-demo", ok: true},
		{name: "0team", ok: true},
		// A namespace may literally be called "all"; k4s uses -A for all namespaces.
		{name: "all", ok: true},
		{name: strings.Repeat("a", 63), ok: true},
		{name: "", want: `invalid namespace "": empty`},
		{name: "Team", want: `invalid namespace "Team"` + chars},
		{name: "Bad_NS", want: `invalid namespace "Bad_NS"` + chars},
		{name: "a.b", want: `invalid namespace "a.b"` + chars},
		{name: "-team", want: `invalid namespace "-team": start and end with a letter or digit`},
		{name: "team-", want: `invalid namespace "team-": start and end with a letter or digit`},
		{name: strings.Repeat("a", 64), want: `invalid namespace "` + strings.Repeat("a", 64) + `": at most 63 characters`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateNamespace(tc.name)
			if tc.ok != (err == nil) {
				t.Fatalf("ValidateNamespace(%q) = %v, want ok=%v", tc.name, err, tc.ok)
			}
			if err == nil {
				return
			}
			if !errors.Is(err, ErrInvalidNamespace) || err.Error() != tc.want {
				t.Fatalf("ValidateNamespace(%q) = %q, want %q (ErrInvalidNamespace)", tc.name, err, tc.want)
			}
		})
	}
}
