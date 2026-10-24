// Package describe is the describe view: `kubectl describe <kind> <name>`
// run through the session's kubectl, exactly as the footer shows it, with
// the built-in describer as the fallback when kubectl is missing, crashes,
// times out or fails for a reason of its own. A NotFound or a Forbidden
// from the API server is the answer, not a reason to fall back: the view
// says the object is gone, or names the refusal and its can-i. The title
// says who wrote the text. The built-in describer knows pods, deployments
// and services; for any other kind, such as a node, the view says what
// kubectl needs when it cannot run.
package describe

import (
	"context"
	"errors"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/async"
	"github.com/LywwKkA-aD/k4s/internal/tui/pager"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

const (
	// fetchTimeout covers both calls of the built-in describer, the object
	// and its events, the second of which can be slow in a busy namespace.
	fetchTimeout      = 10 * time.Second
	minViewportHeight = 5
	// actDescribe is the one action in flight: the fetch.
	actDescribe = "describe"

	sourceBuiltIn = "built-in"
	sourceKubectl = "via kubectl"
)

// Kind is the kind the view describes, as kubectl describe takes it.
type Kind string

// The kinds the built-in describer writes; kubectl describes any kind.
const (
	KindPod        Kind = "pod"
	KindDeployment Kind = "deployment"
	KindService    Kind = "service"
)

// builtIns are the built-in describer's functions by kind.
var builtIns = map[Kind]func(*k8s.Client, context.Context, string, string) (string, error){
	KindPod:        (*k8s.Client).DescribePod,
	KindDeployment: (*k8s.Client).DescribeDeployment,
	KindService:    (*k8s.Client).DescribeService,
}

// Model is the describe view.
type Model struct {
	client    *k8s.Client
	kubectl   Kubectl
	kind      Kind
	namespace string
	name      string

	// tok names this instance; every fetch runs under its next epoch, and
	// inFlight takes only the answer to the fetch in flight, so one meant
	// for another object never lands here.
	tok      async.Token
	inFlight async.InFlight

	pager  pager.Model
	err    error
	loaded bool
	// builtin is set when the text shown is the built-in describer's;
	// source names who wrote it, for the title.
	builtin bool
	source  string
	// builtInTimeout bounds the built-in describer: fetchTimeout, which
	// tests shorten.
	builtInTimeout time.Duration

	refreshKey key.Binding
}

// Option changes how New builds the view.
type Option func(Model) Model

// WithKubectl makes the view run `kubectl describe` through k before it
// falls back to the built-in describer.
func WithKubectl(k Kubectl) Option {
	return func(m Model) Model {
		m.kubectl = k
		return m
	}
}

// New constructs a describe view for the given resource. With a client its
// first fetch is already in flight: Init sends it.
func New(client *k8s.Client, kind Kind, namespace, name string, opts ...Option) Model {
	tok := async.New()
	var inFlight async.InFlight
	if client != nil {
		inFlight, _ = inFlight.Begin(actDescribe, tok)
	}
	m := Model{
		client:         client,
		kind:           kind,
		namespace:      namespace,
		name:           name,
		tok:            tok,
		inFlight:       inFlight,
		pager:          pager.New(),
		builtInTimeout: fetchTimeout,
		refreshKey:     key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
	}
	for _, opt := range opts {
		m = opt(m)
	}
	return m
}

// Init sends the first describe fetch.
func (m Model) Init() tea.Cmd {
	if !m.inFlight.Busy(actDescribe) {
		return nil
	}
	return m.fetch()
}

// output is what a fetch wrote, and why kubectl did not write it.
type output struct {
	text    string
	version string
	builtin bool
	// kubectlErr is why kubectl did not describe; nil when it did or was
	// not asked to.
	kubectlErr error
}

// fetch describes the object under the current Token: kubectl first, the
// built-in describer when kubectl cannot and knows the kind. A NotFound or
// a Forbidden kubectl got from the server is the answer (serverAnswer).
func (m Model) fetch() tea.Cmd {
	k, c, kind, ns, name := m.kubectl, m.client, m.kind, m.namespace, m.name
	limit := m.builtInTimeout
	return async.Run(m.tok, kubectlTimeout+limit, func(ctx context.Context) (output, error) {
		var kubectlErr error
		if k.enabled() {
			text, version, err := k.describe(ctx, kind, ns, name)
			if err == nil {
				return output{text: text, version: version}, nil
			}
			if answer, ok := serverAnswer(err); ok {
				return output{}, answer
			}
			kubectlErr = err
		}
		describe, ok := builtIns[kind]
		if !ok {
			return output{}, kubectlOnlyError{kind: kind, err: kubectlErr}
		}
		text, err := builtIn(ctx, limit, func(ctx context.Context) (string, error) { return describe(c, ctx, ns, name) })
		return output{text: text, builtin: true, kubectlErr: kubectlErr}, err
	})
}

// builtIn runs the built-in describer within limit of its own: a kubectl
// that failed fast leaves the rest of its budget unused, and the
// placeholder must not wait for it on a hung API server.
func builtIn(ctx context.Context, limit time.Duration, describe func(context.Context) (string, error)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	return describe(ctx)
}

// Update handles size, refresh and content; scroll and search keys go to
// the pager. The incoming WindowSizeMsg is already the body's size.
func (m Model) Update(msg tea.Msg) (views.View, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.pager = m.pager.SetSize(msg.Width, max(msg.Height, minViewportHeight))
		return m, nil
	case tea.KeyPressMsg:
		if !m.pager.CapturesKeys() && key.Matches(msg, m.refreshKey) && m.client != nil {
			return m.refresh()
		}
	case async.Result[output]:
		return m.onContent(msg)
	}
	var cmd tea.Cmd
	m.pager, cmd = m.pager.Update(msg)
	return m, cmd
}

// refresh fetches again under the next epoch. A fetch already in flight
// wins: its answer is as fresh as a second one would be.
func (m Model) refresh() (views.View, tea.Cmd) {
	next := m.tok.Next()
	var ok bool
	if m.inFlight, ok = m.inFlight.Begin(actDescribe, next); !ok {
		return m, nil
	}
	m.tok = next
	return m, m.fetch()
}

// onContent takes the answer to the fetch in flight and drops any other:
// one from another describe view, or from a fetch this one has moved past.
// The text is made inert before it is laid out: kubectl prints what the
// cluster holds.
func (m Model) onContent(msg async.Result[output]) (Model, tea.Cmd) {
	var ok bool
	if m.inFlight, ok = m.inFlight.End(actDescribe, msg.Token); !ok {
		return m, nil
	}
	out := msg.Value
	m.err, m.loaded = msg.Err, true
	m.builtin = out.builtin
	m.source = sourceOf(out)
	if msg.Err == nil {
		// The view shows one object, so a later answer is the same text
		// refreshed and the reader stays where they were; the first lands
		// in an empty pager, at the top.
		m.pager = m.pager.Refresh(sanitize.Text(out.text))
	}
	var only kubectlOnlyError
	if errors.As(msg.Err, &only) {
		warn := views.StatusAboutMsg{StatusMsg: views.StatusMsg{Level: status.Warn, Text: only.Error()}, Cmd: m.Command()}
		return m, func() tea.Msg { return warn }
	}
	return m, m.outcomeStatus(out.kubectlErr, msg.Err)
}

func sourceOf(out output) string {
	switch {
	case out.builtin:
		return sourceBuiltIn
	case out.version == "":
		return sourceKubectl
	}
	return sourceKubectl + " " + out.version
}

// fallbackStatus says why kubectl did not describe, about the describe
// command; nothing when it did.
func fallbackStatus(err error, about kubectl.Cmd) tea.Cmd {
	if err == nil {
		return nil
	}
	text, missing := fallbackNote(err)
	level := status.Warn
	if missing {
		level = status.Info
	}
	msg := views.StatusAboutMsg{StatusMsg: views.StatusMsg{Level: level, Text: text}, Cmd: about}
	return func() tea.Msg { return msg }
}

// View renders the text or a placeholder.
func (m Model) View() string {
	if m.client == nil {
		return styles.Warn.Render("no kubeconfig")
	}
	if !m.loaded {
		return styles.Hint.Render("loading describe…")
	}
	if m.err != nil {
		return styles.Warn.Render(m.failureText())
	}
	return m.pager.View()
}

// Title implements views.View: the object, who described it and where
// the view is in the text.
func (m Model) Title() string {
	base := string(m.kind) + " · " + m.name
	if !m.loaded || m.err != nil {
		return base
	}
	base += " · " + m.source
	if pos := m.pager.Position(); pos != "" {
		return base + " · " + pos
	}
	return base
}

// Command implements views.View: the command the view runs. It is
// approximate once the built-in describer has written the text, which
// leaves out what kubectl would show.
func (m Model) Command() kubectl.Cmd {
	c := m.command()
	c.Approx = m.loaded && m.err == nil && m.builtin
	return c
}

// command is describeCommand for the view's object, the zero Cmd for a
// name kubectl would not take as written.
func (m Model) command() kubectl.Cmd {
	c, _ := describeCommand(m.kind, m.namespace, m.name)
	return c
}

// describeCommand is `kubectl describe <kind> <name> -n <ns>`, without -n
// for a cluster-scoped object such as a node. It refuses a kind, name or
// namespace kubectl would not take as written: they come from the
// cluster, and one such as --server=… would read as a flag.
func describeCommand(kind Kind, ns, name string) (kubectl.Cmd, error) {
	if err := kubectl.CheckSubdomain("kind", string(kind)); err != nil {
		return kubectl.Cmd{}, err
	}
	if err := kubectl.CheckSubdomain(string(kind), name); err != nil {
		return kubectl.Cmd{}, err
	}
	if ns == "" {
		return kubectl.New("describe", string(kind), name), nil
	}
	if err := kubectl.CheckLabel("namespace", ns); err != nil {
		return kubectl.Cmd{}, err
	}
	return kubectl.New("describe", string(kind), name, "-n", ns), nil
}

// Help implements views.View.
func (m Model) Help() []key.Binding { return append(m.pager.Help(), m.refreshKey) }

// CapturesKeys implements views.View: the search prompt takes every key.
func (m Model) CapturesKeys() bool { return m.pager.CapturesKeys() }

// Back implements views.BackHandler: Esc clears a search before it leaves.
func (m Model) Back() (views.View, tea.Cmd, bool) {
	if !m.pager.Searching() {
		return m, nil, false
	}
	m.pager = m.pager.ClearSearch()
	return m, nil, true
}

// Close implements views.View. No long-lived resources held.
func (m Model) Close() error { return nil }
