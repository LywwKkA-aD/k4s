package pods

import (
	"slices"

	corev1 "k8s.io/api/core/v1"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/k8s/dash"
)

// Lookup is what a row action learns from its one GET of the pod.
type Lookup struct {
	// Containers are the ones the action offers, in picker order.
	Containers k8s.Containers
	// Preferred is the one a container picker starts on: for logs the one
	// the dashboard's l reads (dash.LogsContainer), for exec the first
	// that runs.
	Preferred string
	// Refusal is why exec cannot open a shell in the pod
	// (k8s.PodState.ExecRefusal), "" when it can try or for another
	// action.
	Refusal string
}

// lookupOf is what pod offers a.
func lookupOf(a action, pod *corev1.Pod) Lookup {
	offered := offered(a, k8s.ContainersOf(pod.Spec))
	switch a {
	case actLogs:
		return Lookup{Containers: offered, Preferred: logsTarget(offered, pod)}
	case actExec:
		state := k8s.PodStateOf(pod)
		target := execTarget(offered, state)
		return Lookup{Containers: offered, Preferred: target, Refusal: state.ExecRefusal(target)}
	}
	return Lookup{Containers: offered}
}

// logsTarget is the container whose logs say what is wrong with pod,
// when it offers one, else the first offered one.
func logsTarget(offered k8s.Containers, pod *corev1.Pod) string {
	names := offered.Names()
	if name, _ := dash.LogsContainer(pod); slices.Contains(names, name) {
		return name
	}
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// execTarget is the container a shell most likely opens in: the first
// offered one that runs, else the first offered one; "" for none.
func execTarget(offered k8s.Containers, state k8s.PodState) string {
	for _, c := range offered {
		if st, ok := state.Container(c.Name); ok && st.Running {
			return c.Name
		}
	}
	if len(offered) == 0 {
		return ""
	}
	return offered[0].Name
}
