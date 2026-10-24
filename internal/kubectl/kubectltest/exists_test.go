package kubectltest_test

import (
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/LywwKkA-aD/k4s/internal/kubectl/kubectltest"
)

func TestExists(t *testing.T) {
	t.Parallel()

	meta := func(ns, name string) metav1.ObjectMeta { return metav1.ObjectMeta{Namespace: ns, Name: name} }
	objs := []runtime.Object{
		&corev1.Pod{ObjectMeta: meta("demo", "web")},
		&corev1.Service{ObjectMeta: meta("demo", "web")},
		&corev1.Event{ObjectMeta: meta("demo", "web.1")},
		&corev1.Node{ObjectMeta: meta("", "node-1")},
		&corev1.Namespace{ObjectMeta: meta("", "demo")},
		&appsv1.Deployment{ObjectMeta: meta("demo", "web")},
		&appsv1.ReplicaSet{ObjectMeta: meta("demo", "web-7d9f")},
		&appsv1.StatefulSet{ObjectMeta: meta("demo", "db")},
		&appsv1.DaemonSet{ObjectMeta: meta("demo", "agent")},
		&batchv1.Job{ObjectMeta: meta("demo", "backup-1")},
		&batchv1.CronJob{ObjectMeta: meta("demo", "backup")},
	}
	cs := fake.NewSimpleClientset(objs...)
	tests := []struct {
		kind, ns, name string
		want           bool
	}{
		{"pod", "demo", "web", true},
		{"pod", "demo", "gone", false},
		{"service", "demo", "web", true},
		{"event", "demo", "web.1", true},
		{"node", "", "node-1", true},
		{"node", "", "node-2", false},
		{"namespace", "", "demo", true},
		{"deployment", "demo", "web", true},
		{"replicaset", "demo", "web-7d9f", true},
		{"statefulset", "demo", "db", true},
		{"daemonset", "demo", "agent", true},
		{"job.batch", "demo", "backup-1", true},
		{"job", "demo", "backup-0", false},
		{"cronjob.batch", "demo", "backup", true},
		{"widget.example.com", "demo", "anything", true},
	}
	for _, tt := range tests {
		t.Run(tt.kind+"/"+tt.name, func(t *testing.T) {
			t.Parallel()
			if got := kubectltest.Exists(cs, tt.kind, tt.ns, tt.name)(); got != tt.want {
				t.Errorf("Exists(%s %s/%s) = %v, want %v", tt.kind, tt.ns, tt.name, got, tt.want)
			}
		})
	}
}
