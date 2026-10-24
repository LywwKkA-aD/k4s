package tuitest

import "github.com/LywwKkA-aD/k4s/internal/kubectl"

// PinnedKubeconfig is the kubeconfig of PinnedSession.
const PinnedKubeconfig = "/home/u/.kube/restricted"

// Pinned is the kubectl command line PinnedSession leads with: "kubectl
// --kubeconfig /home/u/.kube/restricted".
const Pinned = "kubectl --kubeconfig " + PinnedKubeconfig

// PinnedSession is a session started with --kubeconfig PinnedKubeconfig:
// every command it decorates carries the flag, since a bare kubectl in the
// same shell would ask another cluster or user. A view given it spells its
// commands out as Pinned + " …".
func PinnedSession() kubectl.Session {
	return kubectl.Session{Kubeconfig: []string{PinnedKubeconfig}, KubeconfigFlag: true}
}
