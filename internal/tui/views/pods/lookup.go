package pods

import (
	corev1 "k8s.io/api/core/v1"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
)

// Lookup is what a row action learns from its one GET of the pod.
type Lookup struct {
	// Containers are the ones the action offers, in picker order.
	Containers k8s.Containers
	// Refusal is why exec cannot open a shell in the pod
	// (k8s.PodState.ExecRefusal), "" when it can try or for another
	// action.
	Refusal string
}

// lookupOf is what pod offers a.
func lookupOf(a action, pod *corev1.Pod) Lookup {
	offered := offered(a, k8s.ContainersOf(pod.Spec))
	if a != actExec {
		return Lookup{Containers: offered}
	}
	state := k8s.PodStateOf(pod)
	return Lookup{Containers: offered, Refusal: state.ExecRefusal(execTarget(offered, state))}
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
