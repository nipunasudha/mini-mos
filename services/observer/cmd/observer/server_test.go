package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// readEvents returns the first n events on a stream, messages with their offset.
func readEvents(t *testing.T, url string, n int, afterReady func()) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("status %d, content type %q", resp.StatusCode, ct)
	}
	var out []string
	var name string
	sc := bufio.NewScanner(resp.Body)
	for len(out) < n && sc.Scan() {
		if ev, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
			name = ev
		} else if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
			if name == "message" {
				var m Message
				if err := json.Unmarshal([]byte(data), &m); err != nil {
					t.Fatal(err)
				}
				name += fmt.Sprintf(" %d", m.Offset)
			}
			out = append(out, name)
			if name == "ready" && afterReady != nil {
				afterReady()
			}
		}
	}
	return out
}

func testServer(t *testing.T, h *Hub, caughtUp bool) string {
	t.Helper()
	s := httptest.NewServer(newMux(h, func() bool { return caughtUp }, prometheus.NewRegistry()))
	t.Cleanup(s.Close)
	return s.URL
}

func TestStreamReplaysThenSaysReadyThenGoesLive(t *testing.T) {
	h := testHub()
	h.Publish(rec(1, "c-1", `{}`))
	h.Publish(rec(2, "c-2", `{}`))
	url := testServer(t, h, true)
	live := func() { h.Publish(rec(3, "c-2", `{}`)); h.Publish(rec(4, "c-1", `{}`)) }

	if got := strings.Join(readEvents(t, url+"/v1/stream/all", 4, live), ";"); got != "message 1;message 2;ready;message 3" {
		t.Errorf("all: %s", got)
	}
	if got := strings.Join(readEvents(t, url+"/v1/stream/clients/c-2", 3, nil), ";"); got != "message 2;message 3;ready" {
		t.Errorf("client: %s", got)
	}
	// A closed browser must not stay subscribed.
	for range 100 {
		if h.Subscribers() == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("%d subscribers left", h.Subscribers())
}

func TestNoStreamUntilCaughtUp(t *testing.T) {
	// Otherwise old messages would arrive after `ready` and look live.
	url := testServer(t, testHub(), false)
	for _, path := range []string{"/v1/stream/all", "/v1/stream/clients/c-1", "/readyz"} {
		resp, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("%s = %d, want 503", path, resp.StatusCode)
		}
	}
}

func TestThereIsNoStreamWithoutAScope(t *testing.T) {
	url := testServer(t, testHub(), true)
	for _, path := range []string{"/v1/stream", "/v1/stream/", "/v1/stream/clients", "/v1/stream/clients/"} {
		resp, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, resp.StatusCode)
		}
	}
}
