package main

import (
	"fmt"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// newMux has two stream addresses instead of one with an optional filter. A caller that
// forgot a filter would show one client everybody's events; a wrong address is just a 404.
func newMux(h *Hub, caughtUp func() bool, reg *prometheus.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !caughtUp() {
			http.Error(w, "still reading old messages", http.StatusServiceUnavailable)
		}
	})
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	stream := func(scope func(*http.Request) Scope) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			// Before we have caught up, old messages would arrive after `ready` and look live.
			if !caughtUp() {
				http.Error(w, "still reading old messages", http.StatusServiceUnavailable)
				return
			}
			serveStream(w, r, h, scope(r))
		}
	}
	mux.HandleFunc("GET /v1/stream/all", stream(func(*http.Request) Scope { return Scope{All: true} }))
	mux.HandleFunc("GET /v1/stream/clients/{id}", stream(func(r *http.Request) Scope { return Scope{ClientID: r.PathValue("id")} }))
	return mux
}

// serveStream sends the buffered messages, then `ready`, then everything new as it happens.
func serveStream(w http.ResponseWriter, r *http.Request, h *Hub, scope Scope) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	rc := http.NewResponseController(w)
	write := func(f frame) error {
		// Without a deadline, a browser that vanished would hold this goroutine for minutes.
		if err := rc.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return err
		}
		_, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", f.event, f.data)
		return err
	}

	replay, sub := h.Subscribe(scope)
	defer h.Unsubscribe(sub)
	for _, m := range replay {
		if write(frame{"message", mustJSON(m)}) != nil {
			return
		}
	}
	if write(frame{"ready", []byte("{}")}) != nil || rc.Flush() != nil {
		return
	}
	for {
		select {
		case <-r.Context().Done(): // the browser left, or we are shutting down
			return
		case f, ok := <-sub.frames:
			if !ok { // dropped for being too slow
				return
			}
			if write(f) != nil || rc.Flush() != nil {
				return
			}
		}
	}
}
