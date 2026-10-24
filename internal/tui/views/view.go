package views

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
)

// View is the contract every k4s screen implements. It mirrors tea.Model,
// except that Update returns a View (so the root keeps the concrete screen
// without type assertions) and View returns the body as a string: only the
// root model builds the frame.
type View interface {
	// Init returns the screen's first command, run when it is mounted.
	Init() tea.Cmd

	// Update handles a message and returns the next state of the screen.
	Update(msg tea.Msg) (View, tea.Cmd)

	// View renders the body between the root's header and footer.
	View() string

	// Title is rendered in the header.
	Title() string

	// Command is the kubectl command the view's current state maps to. The
	// root shows it in the footer's second row, with --context and
	// --kubeconfig added when a pasted copy would otherwise reach another
	// cluster, and `y` copies it. Build it with kubectl.New or a builder
	// (kubectl.PodLogs, kubectl.SelectorLogs, kubectl.Exec, LogsCommand);
	// never add --context, --kubeconfig or an ApproxMark yourself. Set
	// Approx only where k4s does more or less than the command would. The
	// zero Cmd leaves the row empty.
	Command() kubectl.Cmd

	// Help returns the view-specific bindings to render in the footer next to
	// the global ones.
	Help() []key.Binding

	// CapturesKeys reports whether the view currently owns the keyboard —
	// for example because a textinput is focused (filter prompt, search
	// prompt). When true the root model must forward all keystrokes to the
	// view instead of running its own global bindings, so that 'q', ':', '?'
	// reach the input rather than being swallowed as navigation.
	CapturesKeys() bool

	// Close releases resources held by the view (open log streams, watchers,
	// goroutines). Called by the root model whenever the view is replaced or
	// popped from history. Must be safe to call multiple times.
	Close() error
}

// StatusMsg asks the root model to show Text in the footer's status row.
// Errors stay until the next key or status.TTL, whichever is later; every
// other level for status.TTL. A view emits it instead of failing silently,
// for example "deployment web has 0 replicas".
type StatusMsg struct {
	Level status.Level
	Text  string
}

// StatusAboutMsg is a StatusMsg about Cmd: while it shows, the footer's
// command row shows Cmd instead of the view's and y copies it, so a
// warning that outlives its view still names the command it is about.
// It is a type of its own because kubectl.Cmd is not comparable and
// StatusMsg is.
type StatusAboutMsg struct {
	StatusMsg
	Cmd kubectl.Cmd
}

// ToastMsg is news a view brings unasked, such as the change a dashboard
// poll found. The root shows it as a StatusMsg, except while an error is
// showing: no poll replaces an error before the user has pressed a key.
// Failing news goes at status.Alert. It is comparable, like StatusMsg.
type ToastMsg struct {
	Level status.Level
	Text  string
}

// NamespaceSelectedMsg is emitted by the namespaces view when the user picks
// a namespace; the root model handles it by updating the active namespace and
// switching to the pods view. Empty string means "all namespaces".
type NamespaceSelectedMsg struct {
	Namespace string
}

// NamespaceFallbackMsg is emitted by a list view, View (its Title), asked
// for every namespace when RBAC refused that and it lists the kubeconfig
// context's namespace, Namespace, instead. With the list on screen the
// root makes Namespace the active namespace without rebuilding the view,
// so the header names it; with the list left before the message landed,
// the root gives Namespace to the list's history entry. Either way Esc
// back to the list does not ask for every namespace again. Build it with
// NamespaceFallback.
type NamespaceFallbackMsg struct {
	View      string
	Namespace string
}

// NamespaceFallback is the Cmd the list view titled view returns, next to
// its first list in namespace, when it falls back from every namespace to
// namespace.
func NamespaceFallback(view, namespace string) tea.Cmd {
	msg := NamespaceFallbackMsg{View: view, Namespace: namespace}
	return func() tea.Msg { return msg }
}

// ContextSelectedMsg is emitted by the contexts view when the user picks a
// kubeconfig context. The root model rebuilds k8s.Client against that
// context from the same kubeconfig, drops navigation history and every
// saved State (they referenced resources that may not exist in the new
// cluster), moves to the context's own namespace and lands the user on the
// dashboard.
type ContextSelectedMsg struct {
	Name string
}

// DescribeRequestMsg is emitted when a list view (pods, deployments, ...) wants
// to open a describe screen for the resource currently under the cursor.
type DescribeRequestMsg struct {
	Kind      string
	Namespace string
	Name      string
}

// OpenViewMsg asks the root to open the list view Name (a command bar
// name: "pods", "deployments", "services", "events", "nodes",
// "namespaces", "top"), one Esc from the view that asked, as typing its
// command does: a namespaced list in Namespace ("" for every namespace)
// as `:<name> <namespace>` does, a cluster-wide one as `:<name>`. A
// non-zero State opens it in that state, such as the events view with
// only the warnings (Mode ModeWarnings).
type OpenViewMsg struct {
	Name      string
	Namespace string
	State     State
}

// The State values a view opened with OpenViewMsg can start in.
const (
	// ModeWarnings is the events view's Mode with only the warnings
	// (--types=Warning).
	ModeWarnings = "warnings"
	// ModeNodes is the top view's Mode for nodes instead of pods.
	ModeNodes = "nodes"
	// SortMemory is the top view's Sort by memory instead of CPU.
	SortMemory = "memory"
)

// ResourceRef names the object a request was made for: the row the user
// acted on, which may stand for several pods. Kind is the name kubectl
// takes ("pod", "deployment", "service", "namespace"); Namespace is ""
// for a cluster-scoped object.
type ResourceRef struct {
	Kind      string
	Namespace string
	Name      string
}

// Selection is implemented by views that show one object or have a row
// under the cursor, for the root to act on: o opens that object's YAML.
// ok is false while the list is empty or still loading, or on a row that
// is no object (the namespaces view's <all>); the root then says so in the
// status row.
type Selection interface {
	Selected() (ref ResourceRef, ok bool)
}

// YAMLRequestMsg asks the root to open the YAML view of Ref: `kubectl get
// <kind> <name> -n <ns> -o yaml`. The root sends it to itself on o, for
// the current view's Selection.
type YAMLRequestMsg struct {
	Ref ResourceRef
}

// TailPromptRequestMsg asks the root model to open the tail-lines prompt for
// the given pods. Container is forwarded through to the eventual
// LogsRequestMsg — list views that already know the target container (e.g.
// pods view after a successful container picker round-trip) populate it,
// list views that don't (single-container pods) leave it empty so kubectl
// picks the default container.
//
// Target is the row the logs were asked for; the prompt's title names it
// ("tail lines · deployment/web · ns demo"). Left zero, the title names
// the pods instead.
//
// Logs is the resolved deployment or service behind Pods, zero for a
// single pod: LogsCommand turns it into the selector command the prompt
// previews and the logs view shows. Detached marks a request whose row
// the cursor has left while it resolved; the prompt still opens, marked
// "(not the selected row)", and Esc cancels it.
type TailPromptRequestMsg struct {
	Namespace string
	Pods      []string
	Container string
	Target    ResourceRef
	Logs      k8s.LogTarget
	Detached  bool
}

// LogsRequestMsg is dispatched (by the root, after the tail prompt closes)
// to actually open the streaming logs view. Target and Logs come from the
// TailPromptRequestMsg it answers.
//
// Previous opens one pod's logs on the previous instance of its container
// (kubectl logs --previous), as p in the logs view does; a view sends it
// directly, without the tail prompt, since that log has ended.
type LogsRequestMsg struct {
	Namespace string
	Pods      []string
	Tail      int64
	Container string
	Target    ResourceRef
	Logs      k8s.LogTarget
	Previous  bool
}

// ContainerPromptRequestMsg asks the root model to open the container picker
// for a multi-container pod (or for a deployment whose pod template has more
// than one container). Once the user picks one, the root dispatches the
// next msg according to NextKind:
//
//	"logs"  → views.TailPromptRequestMsg{Namespace, Pods, Container, Target, Logs}
//	"exec"  → views.ExecRequestMsg{Namespace, Pod: Pods[0], Container, Shell}
//
// list views with only one container should bypass this message entirely
// and emit the next-kind msg directly. Target names the row in the
// picker's title; Target, Logs and Detached are carried on to the tail
// prompt. Detached has the meaning it has on TailPromptRequestMsg: the
// picker shows "(not the selected row)".
//
// Init names the entries of Containers that are init containers or native
// sidecars (k8s.Containers.InitNames). The picker labels them init:<name>;
// the label is display only, and the chosen container is the bare name.
//
// Shell is the shell an exec runs, ExecShell or WindowsShell, as the view
// that looked the pod up found it: the picker previews it and carries it
// on to the ExecRequestMsg.
//
// Default is the container the picker starts on, such as the init
// container that keeps a pod from starting; "" or a name Containers
// lacks is the first.
type ContainerPromptRequestMsg struct {
	Namespace  string
	Pods       []string
	Containers []string
	Init       []string
	NextKind   string // "logs" or "exec"
	Target     ResourceRef
	Logs       k8s.LogTarget
	Detached   bool
	Shell      string
	Default    string
}

// ExecRequestMsg drops the user into a kubectl-exec shell against the named
// pod / container. The root model handles this via tea.ExecProcess so the
// TUI exits cleanly while the shell runs and resumes when it finishes.
type ExecRequestMsg struct {
	Namespace string
	Pod       string
	Container string // optional; "" = kubectl picks default
	// Shell is the shell to run, ExecShell or WindowsShell, as the view
	// that looked the pod up found it; ExecCommand previews it. Left
	// empty, the root looks the pod up itself before it starts one.
	Shell string
}

// ForwardRequestMsg is emitted by services/pods/deployments views when the
// user presses 'f' on a row. The root model opens a port-prompt and, on
// confirm, calls forwards.Manager.Register + Start. RemotePort is the
// suggested default — for services it comes from the service's first
// declared port, for pods/deployments the user supplies it.
type ForwardRequestMsg struct {
	Kind       string // "service" | "pod" | "deployment"
	Namespace  string
	Name       string
	RemotePort uint16 // 0 → no hint, user picks both
}
