package dash

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// A request's wall time stretches the fast tier when the API is slow. An
// exec credential plugin runs inside the request, before it goes out, and
// a slow one (aws eks get-token, kubelogin) would read as a slow API. The
// dashboard's clients wrap the transport under the plugin's (client-go
// applies rest.Config.WrapTransport first, the plugin's wrapper after it)
// to stamp when a request first reaches the wire; wall time counts from
// there.

// sentKey keys the stamp a request family's context carries.
type sentKey struct{}

// sent is when a request family first reached the wire.
type sent struct {
	mu sync.Mutex
	at time.Time
}

func withSent(ctx context.Context) (context.Context, *sent) {
	s := &sent{}
	return context.WithValue(ctx, sentKey{}, s), s
}

func (s *sent) mark() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.at.IsZero() {
		s.at = time.Now()
	}
}

// since is the time from the first request on the wire to now, or from
// start when none was stamped: a client without the wrapper, or a
// request refused before it went out.
func (s *sent) since(start time.Time) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.at.IsZero() {
		return time.Since(start)
	}
	return time.Since(s.at)
}

// stampWire is the transport wrapper that stamps the request's context.
func stampWire(next http.RoundTripper) http.RoundTripper { return wire{next: next} }

type wire struct{ next http.RoundTripper }

func (w wire) RoundTrip(r *http.Request) (*http.Response, error) {
	if s, ok := r.Context().Value(sentKey{}).(*sent); ok {
		s.mark()
	}
	return w.next.RoundTrip(r)
}
