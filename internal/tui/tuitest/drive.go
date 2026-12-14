package tuitest

import (
	"fmt"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	// DefaultCmdTimeout is how long the driver waits for one Cmd. Watch
	// tickers (5s), cursor blinks (530ms) and stream reads that have
	// nothing to deliver never finish inside it and are skipped, so a test
	// never waits on wall-clock timers. Work against the fake clientset
	// usually finishes well inside it, but not always: under -race and a
	// loaded machine a Cmd can wait longer than this to be scheduled, and
	// its reply is then lost. A model whose timers all run on injected
	// clocks is driven with Injected set instead.
	DefaultCmdTimeout = 250 * time.Millisecond

	// HangGuard is the Guard of an Injected Driver that sets none.
	HangGuard = 30 * time.Second

	// DefaultMaxMsgs caps how many messages one input may cause to be fed
	// back, so a Cmd that keeps re-arming itself fails the test instead of
	// hanging it.
	DefaultMaxMsgs = 1000
)

// Model is what the driver feeds: the root model, whose Update returns a
// tea.Model, and every view, whose Update returns a views.View. R is that
// result type; the driver asserts each result back to the caller's M.
type Model[R any] interface {
	Init() tea.Cmd
	Update(msg tea.Msg) (R, tea.Cmd)
}

// Driver feeds messages through a model the way tea.Program does: every
// returned Cmd runs, tea.Batch children run concurrently, tea.Sequence
// children run in order, and each produced message goes back into the model.
// The zero value uses DefaultCmdTimeout and DefaultMaxMsgs.
type Driver struct {
	// CmdTimeout bounds each Cmd the driver may skip: every Cmd, unless
	// the driver is Injected. A Cmd still running at the deadline is
	// abandoned: its goroutine finishes on its own and its message is
	// dropped.
	CmdTimeout time.Duration
	// MaxMsgs bounds the messages fed back for one input.
	MaxMsgs int
	// Injected says the model arms every timer on an injected clock
	// (asynctest.Clock, asynctest.Instant), so no Cmd waits on wall time
	// and every Cmd is work to wait for, however slowly it is scheduled.
	// Guard then only stops a hung Cmd, and a Cmd that reaches it fails
	// the test instead of being skipped. Only the Waits get CmdTimeout.
	Injected bool
	// Guard bounds the Cmds an Injected driver waits for; HangGuard when
	// unset.
	Guard time.Duration
	// Waits lists the source files, by path suffix, of the Cmds that wait
	// on events from outside the model, such as a log stream or the
	// forwards Manager: "views/logs/session.go". Under tea.Program such a
	// Cmd runs until its next event, so an Injected driver gives it
	// CmdTimeout and skips it when nothing came, as the default driver
	// skips every slow Cmd. The file is where the Cmd's function is
	// written, which inlining does not change.
	Waits []string
}

// cmdTimeout is how long the driver waits for cmd.
func (d Driver) cmdTimeout(cmd tea.Cmd) time.Duration {
	switch {
	case d.hangs(cmd) && d.Guard > 0:
		return d.Guard
	case d.hangs(cmd):
		return HangGuard
	case d.CmdTimeout > 0:
		return d.CmdTimeout
	}
	return DefaultCmdTimeout
}

// hangs reports whether a Cmd still running at its deadline hangs: under
// an Injected driver, any Cmd but one of the Waits.
func (d Driver) hangs(cmd tea.Cmd) bool {
	return d.Injected && !d.waits(cmd)
}

// waits reports whether cmd's function is written in one of the Waits.
func (d Driver) waits(cmd tea.Cmd) bool {
	if len(d.Waits) == 0 {
		return false
	}
	file := cmdFile(cmd)
	return slices.ContainsFunc(d.Waits, func(suffix string) bool { return strings.HasSuffix(file, suffix) })
}

func (d Driver) maxMsgs() int {
	if d.MaxMsgs > 0 {
		return d.MaxMsgs
	}
	return DefaultMaxMsgs
}

// standard is the Driver of Drive, Init, Step, Collect and Mount.
var standard Driver

// UseDriver makes d the Driver of Drive, Init, Step, Collect and Mount for
// the rest of the test binary. Call it from TestMain before m.Run, in a
// package whose tests arm every timer on an injected clock: Driver{Injected:
// true} then waits for every Cmd instead of skipping the slow ones.
func UseDriver(d Driver) {
	standard = d
}

// Drive feeds msgs into m one at a time with the standard Driver. Each input
// settles (its Cmds run and their messages are fed back, recursively)
// before the next one goes in, like a user typing slowly. It returns the
// final model and every message the Cmds produced, in delivery order. A
// tea.QuitMsg is recorded and stops the drive, as it stops a program.
func Drive[M Model[R], R any](t testing.TB, m M, msgs ...tea.Msg) (M, []tea.Msg) {
	t.Helper()
	return DriveWith(t, standard, m, msgs...)
}

// DriveWith is Drive with an explicit Driver.
func DriveWith[M Model[R], R any](t testing.TB, d Driver, m M, msgs ...tea.Msg) (M, []tea.Msg) {
	t.Helper()
	r := runner{t: t, d: d}
	var emitted []tea.Msg
	for _, in := range msgs {
		next, out, quit := settle[M, R](r, m, []tea.Msg{in})
		m = next
		emitted = append(emitted, out...)
		if quit {
			break
		}
	}
	return m, emitted
}

// Init runs m.Init() and drives the messages it produces, the way a program
// starts a model. It returns the settled model and every produced message.
func Init[M Model[R], R any](t testing.TB, m M) (M, []tea.Msg) {
	t.Helper()
	return InitWith(t, standard, m)
}

// InitWith is Init with an explicit Driver.
func InitWith[M Model[R], R any](t testing.TB, d Driver, m M) (M, []tea.Msg) {
	t.Helper()
	r := runner{t: t, d: d}
	first := r.collect(m.Init())
	next, out, _ := settle[M, R](r, m, first)
	return next, slices.Concat(first, out)
}

// Step delivers one message and runs the returned Cmd, but does not feed the
// produced messages back. Use it to look at what a single Update asked for,
// for example a fetch that must not be issued twice while one is in flight.
func Step[M Model[R], R any](t testing.TB, m M, msg tea.Msg) (M, []tea.Msg) {
	t.Helper()
	r := runner{t: t, d: standard}
	next := update(t, m, msg)
	return next.model, r.collect(next.cmd)
}

// Collect runs cmd with the standard Driver and returns the messages it
// produces, expanding batches and sequences. Nothing is fed back.
func Collect(t testing.TB, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	return runner{t: t, d: standard}.collect(cmd)
}

// settle feeds pending through m, then everything the resulting Cmds
// produce, until nothing is left. The bool reports that a tea.QuitMsg was
// reached.
func settle[M Model[R], R any](r runner, m M, pending []tea.Msg) (M, []tea.Msg, bool) {
	r.t.Helper()
	queue := slices.Clone(pending)
	var emitted []tea.Msg
	for fed := 0; fed < len(queue); fed++ {
		msg := queue[fed]
		if _, quit := msg.(tea.QuitMsg); quit {
			return m, emitted, true
		}
		if fed == r.d.maxMsgs() {
			r.t.Fatalf("tuitest: model did not settle after %d messages, last %T", fed, msg)
		}
		next := update(r.t, m, msg)
		m = next.model
		out := r.collect(next.cmd)
		emitted = append(emitted, out...)
		queue = append(queue, out...)
	}
	return m, emitted, false
}

type updated[M any] struct {
	model M
	cmd   tea.Cmd
}

// update calls m.Update and asserts the result keeps the caller's type, so
// tests get their concrete model (or interface) back without assertions.
func update[M Model[R], R any](t testing.TB, m M, msg tea.Msg) updated[M] {
	t.Helper()
	next, cmd := m.Update(msg)
	typed, ok := any(next).(M)
	if !ok {
		t.Fatalf("tuitest: Update(%T) returned %T, want %T", msg, next, m)
	}
	return updated[M]{model: typed, cmd: cmd}
}

// runner executes Cmd trees under one Driver's limits.
type runner struct {
	t testing.TB
	d Driver
}

// collect runs cmd and returns the messages it produced: none for a nil
// Cmd, a nil message or a Cmd that missed its deadline; the expanded
// children for a batch or sequence.
func (r runner) collect(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg, ok := r.call(cmd)
	if !ok || msg == nil {
		return nil
	}
	if batch, isBatch := msg.(tea.BatchMsg); isBatch {
		return r.concurrently(batch)
	}
	if seq, isSeq := sequence(msg); isSeq {
		return r.inOrder(seq)
	}
	return []tea.Msg{msg}
}

func (r runner) concurrently(cmds []tea.Cmd) []tea.Msg {
	results := make([][]tea.Msg, len(cmds))
	var wg sync.WaitGroup
	for i, c := range cmds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = r.collect(c)
		}()
	}
	wg.Wait()
	return slices.Concat(results...)
}

func (r runner) inOrder(cmds []tea.Cmd) []tea.Msg {
	results := make([][]tea.Msg, 0, len(cmds))
	for _, c := range cmds {
		results = append(results, r.collect(c))
	}
	return slices.Concat(results...)
}

type callResult struct {
	msg      tea.Msg
	panicked any
}

// call runs cmd on its own goroutine and waits up to the Cmd deadline. A
// panic inside the Cmd fails the test instead of killing the test binary.
// Past the deadline a Cmd an Injected driver waits for fails the test;
// any other is skipped, and a work reply it brings back late is noted in
// the test's log.
func (r runner) call(cmd tea.Cmd) (tea.Msg, bool) {
	done := make(chan callResult, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- callResult{panicked: p}
			}
		}()
		done <- callResult{msg: cmd()}
	}()
	deadline := r.d.cmdTimeout(cmd)
	timer := time.NewTimer(deadline)
	defer timer.Stop()
	select {
	case res := <-done:
		if res.panicked != nil {
			r.t.Errorf("tuitest: Cmd panicked: %v", res.panicked)
			return nil, false
		}
		return res.msg, true
	case <-timer.C:
		if r.d.hangs(cmd) {
			r.t.Errorf("tuitest: Cmd %s still runs after %v; with every clock injected none waits on wall time, so it hangs",
				cmdName(cmd), deadline)
			return nil, false
		}
		go noteLate(r.t, logFor(r.t), deadline, done)
		return nil, false
	}
}

var cmdType = reflect.TypeFor[tea.Cmd]()

// cmdName is the name of cmd's function, which names the closure that
// returned it ("logs.waitOrDrainCmd.func1").
func cmdName(cmd tea.Cmd) string {
	f := runtime.FuncForPC(reflect.ValueOf(cmd).Pointer())
	if f == nil {
		return "?"
	}
	name := f.Name()
	return name[strings.LastIndex(name, "/")+1:]
}

// cmdFile is the source file cmd's function is written in.
func cmdFile(cmd tea.Cmd) string {
	pc := reflect.ValueOf(cmd).Pointer()
	f := runtime.FuncForPC(pc)
	if f == nil {
		return ""
	}
	file, _ := f.FileLine(pc)
	return filepath.ToSlash(file)
}

// sequence unpacks the framework's unexported tea.Sequence message: any
// slice of Cmds that is not a tea.BatchMsg.
func sequence(msg tea.Msg) ([]tea.Cmd, bool) {
	v := reflect.ValueOf(msg)
	if v.Kind() != reflect.Slice || v.Type().Elem() != cmdType {
		return nil, false
	}
	out := make([]tea.Cmd, v.Len())
	for i := range out {
		c, _ := v.Index(i).Interface().(tea.Cmd)
		out[i] = c
	}
	return out, true
}

// IsExec reports whether msg asks the program to hand the terminal to an
// external process (tea.ExecProcess). The driver never runs that process.
func IsExec(msg tea.Msg) bool {
	return fmt.Sprintf("%T", msg) == "tea.execMsg"
}

// IsQuit reports whether msg is the framework's quit request.
func IsQuit(msg tea.Msg) bool {
	_, ok := msg.(tea.QuitMsg)
	return ok
}

// Mount sizes m to width x height, then starts it with Init, the way the
// root brings up a view after a switch. It returns every produced message.
func Mount[M Model[R], R any](t testing.TB, m M, width, height int) (M, []tea.Msg) {
	t.Helper()
	return MountWith(t, standard, m, width, height)
}

// MountWith is Mount with an explicit Driver.
func MountWith[M Model[R], R any](t testing.TB, d Driver, m M, width, height int) (M, []tea.Msg) {
	t.Helper()
	sized, resized := DriveWith(t, d, m, Resize(width, height))
	started, initial := InitWith(t, d, sized)
	return started, slices.Concat(resized, initial)
}
