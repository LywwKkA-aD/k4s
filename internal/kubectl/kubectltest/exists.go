package kubectltest

import (
	"context"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// getter fetches one object of a kind.
type getter func(ctx context.Context, cs kubernetes.Interface, ns, name string) error

// getters are keyed by the resource word k4s puts in a command (pod,
// job.batch is job).
var getters = map[string]getter{
	"pod": func(ctx context.Context, cs kubernetes.Interface, ns, name string) error {
		_, err := cs.CoreV1().Pods(ns).Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"service": func(ctx context.Context, cs kubernetes.Interface, ns, name string) error {
		_, err := cs.CoreV1().Services(ns).Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"event": func(ctx context.Context, cs kubernetes.Interface, ns, name string) error {
		_, err := cs.CoreV1().Events(ns).Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"endpoints": func(ctx context.Context, cs kubernetes.Interface, ns, name string) error {
		_, err := cs.CoreV1().Endpoints(ns).Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"node": func(ctx context.Context, cs kubernetes.Interface, _, name string) error {
		_, err := cs.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"namespace": func(ctx context.Context, cs kubernetes.Interface, _, name string) error {
		_, err := cs.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"deployment": func(ctx context.Context, cs kubernetes.Interface, ns, name string) error {
		_, err := cs.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"replicaset": func(ctx context.Context, cs kubernetes.Interface, ns, name string) error {
		_, err := cs.AppsV1().ReplicaSets(ns).Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"statefulset": func(ctx context.Context, cs kubernetes.Interface, ns, name string) error {
		_, err := cs.AppsV1().StatefulSets(ns).Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"daemonset": func(ctx context.Context, cs kubernetes.Interface, ns, name string) error {
		_, err := cs.AppsV1().DaemonSets(ns).Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"job": func(ctx context.Context, cs kubernetes.Interface, ns, name string) error {
		_, err := cs.BatchV1().Jobs(ns).Get(ctx, name, metav1.GetOptions{})
		return err
	},
	"cronjob": func(ctx context.Context, cs kubernetes.Interface, ns, name string) error {
		_, err := cs.BatchV1().CronJobs(ns).Get(ctx, name, metav1.GetOptions{})
		return err
	},
}

// Exists returns the check Gate.RunObject asks whether an object is still
// there: kind is the resource word of the command (pod, job.batch), name
// the object's, namespace empty for a cluster-scoped one. A kind it cannot
// look up counts as there, so its command must succeed.
func Exists(cs kubernetes.Interface, kind, namespace, name string) func() bool {
	word, _, _ := strings.Cut(kind, ".")
	get, ok := getters[word]
	return func() bool {
		if !ok {
			return true
		}
		ctx, cancel := context.WithTimeout(context.Background(), RunTimeout)
		defer cancel()
		return !apierrors.IsNotFound(get(ctx, cs, namespace, name))
	}
}
