package tuitest

import (
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// asyncPkg is where async.Result, the reply of every async.Run, lives.
const asyncPkg = "github.com/LywwKkA-aD/k4s/internal/tui/async"

// isWorkReply reports whether msg is an async.Result: the reply of a
// request, not a timer going off. A model that never gets one keeps
// waiting for it, so a test that loses one sees a frozen clock or a
// spinner that never stops rather than the lost reply.
func isWorkReply(msg any) bool {
	t := reflect.TypeOf(msg)
	return t != nil && t.PkgPath() == asyncPkg && strings.HasPrefix(t.Name(), "Result[")
}

// noteLate waits for a Cmd the driver skipped at its deadline and, when it
// answers with a work reply while the test still runs, says so in the
// test's log. It is a log line and not a failure because the test may
// pass without the reply; when it fails, the line names the cause. logs
// must be taken while the test runs, so its cleanup is registered.
func noteLate(t testing.TB, logs *testLog, deadline time.Duration, done <-chan callResult) {
	skipped := time.Now()
	res := <-done
	if !isWorkReply(res.msg) {
		return
	}
	logs.mu.Lock()
	defer logs.mu.Unlock()
	if logs.over {
		return
	}
	t.Logf("tuitest: %T came back %v after the %v Cmd deadline and was dropped; "+
		"drive a model whose clocks are all injected with Driver{Injected: true}",
		res.msg, time.Since(skipped).Round(time.Millisecond), deadline)
}

// testLog guards logging from a goroutine that may outlive its test:
// testing panics on a Logf after the test has finished.
type testLog struct {
	mu   sync.Mutex
	over bool
}

var testLogs sync.Map // testing.TB -> *testLog

func logFor(t testing.TB) *testLog {
	fresh := &testLog{}
	got, loaded := testLogs.LoadOrStore(t, fresh)
	logs, _ := got.(*testLog)
	if loaded {
		return logs
	}
	t.Cleanup(func() {
		logs.mu.Lock()
		logs.over = true
		logs.mu.Unlock()
		testLogs.Delete(t)
	})
	return logs
}
