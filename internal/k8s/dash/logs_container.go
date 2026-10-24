package dash

import corev1 "k8s.io/api/core/v1"

// LogsContainer names the container whose logs say what is wrong with
// pod, by the rule the dashboard's logs suggestions follow: the init
// container that blocks the pod, else the container that is crashing or
// was terminated, else the one restarting most, else the first. init
// reports an init container. Other views reuse it to pick a container.
func LogsContainer(pod *corev1.Pod) (name string, init bool) {
	return crashContainer(*pod)
}
