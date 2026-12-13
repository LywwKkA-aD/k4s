package dash

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TestEventObjectsArePlacedAsTheEventsViewPlacesThem: a row's object lives
// where kubectl describe finds it. A namespaced kind whose involvedObject
// leaves the namespace out lives in the event's own namespace (as the
// events view and kubectl read it), and a cluster-scoped kind in none,
// whatever the event says.
func TestEventObjectsArePlacedAsTheEventsViewPlacesThem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name               string
		eventNS            string
		apiVersion, kind   string
		objectNS, objectNm string
		wantNS             string
	}{
		{name: "namespaced kind left unplaced", eventNS: "default", apiVersion: "v1", kind: "Endpoints", objectNm: "traefik", wantNS: "default"},
		{name: "namespaced kind placed", eventNS: "default", apiVersion: "v1", kind: "Pod", objectNS: "shop", objectNm: "web-1", wantNS: "shop"},
		{name: "grouped namespaced kind left unplaced", eventNS: "shop", apiVersion: "apps/v1", kind: "Deployment", objectNm: "web", wantNS: "shop"},
		{name: "cluster-scoped kind", eventNS: "default", apiVersion: "v1", kind: "Node", objectNm: "k3s-1", wantNS: ""},
		{name: "cluster-scoped kind with a namespace written in", eventNS: "default", apiVersion: "v1", kind: "Node", objectNS: "default", objectNm: "k3s-1", wantNS: ""},
		{name: "unknown kind keeps what the event says", eventNS: "default", apiVersion: "example.com/v1", kind: "Widget", objectNm: "w", wantNS: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := corev1.Event{
				ObjectMeta: metav1.ObjectMeta{Namespace: tt.eventNS, Name: "e.1"},
				InvolvedObject: corev1.ObjectReference{
					APIVersion: tt.apiVersion, Kind: tt.kind, Namespace: tt.objectNS, Name: tt.objectNm,
				},
				Type: corev1.EventTypeWarning, Reason: "FailedToCreateEndpoint",
			}
			got := eventsFrom([]corev1.Event{e})
			if len(got) != 1 {
				t.Fatalf("eventsFrom kept %d events, want 1", len(got))
			}
			if got[0].namespace != tt.wantNS {
				t.Errorf("namespace = %q, want %q", got[0].namespace, tt.wantNS)
			}
		})
	}
}
