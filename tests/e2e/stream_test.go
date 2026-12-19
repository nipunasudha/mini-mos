//go:build e2e

package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

type streamMessage struct {
	Topic string `json:"topic"`
	Key   string `json:"key"`
	Value struct {
		Type     string `json:"type"`
		ClientID string `json:"client_id"`
	} `json:"value"`
}

// follow reads a live stream until stop says so or the timeout passes, and returns the messages.
func follow(t *testing.T, path string, stop func([]streamMessage) bool) []streamMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, observerURL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req) // not httpc: its timeout would cut the stream off
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: status %d", path, resp.StatusCode)
	}
	var got []streamMessage
	event := ""
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(nil, 1<<20) // the admin state is larger than the default line limit
	for sc.Scan() {
		if e, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
			event = e
		} else if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok && event == "message" {
			var m streamMessage
			if err := json.Unmarshal([]byte(data), &m); err != nil {
				t.Fatalf("%s: %v", data, err)
			}
			got = append(got, m)
		}
		if stop(got) {
			break
		}
	}
	return got
}

func types(ms []streamMessage) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Value.Type)
	}
	return out
}

// One client's stream shows its whole payment, and nothing of another client's.
func testStreamShowsOnlyOwnEvents(t *testing.T) {
	if observerURL == "" {
		t.Skip("OBSERVER_URL not set")
	}
	eventually(t, timeout, time.Second, func() error {
		resp, err := httpc.Get(observerURL + "/readyz")
		if err != nil {
			return err
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("observer not ready: %d", resp.StatusCode)
		}
		return nil
	})
	a, b := newClient(t), newClient(t)
	a.mustDeposit(t, 250000)
	b.mustDeposit(t, 250000)

	settled := func(ms []streamMessage) bool { return slices.Contains(types(ms), "payment.settled") }
	for _, c := range []*client{a, b} {
		got := follow(t, "/v1/stream/clients/"+c.id, settled)
		for _, want := range []string{"deposits.allocated", "pots.shortfall", "payment.requested", "payment.sent", "payment.settled"} {
			if !slices.Contains(types(got), want) {
				t.Errorf("%s: no %s in %v", c.id, want, types(got))
			}
		}
		for _, m := range got {
			if m.Key != c.id || m.Value.ClientID != c.id {
				t.Errorf("%s was shown a message of %q on %s", c.id, m.Value.ClientID, m.Topic)
			}
		}
	}

	// The same two clients are both visible to the admin, so the check above was not empty.
	both := func(ms []streamMessage) bool {
		has := func(id string) bool {
			return slices.ContainsFunc(ms, func(m streamMessage) bool { return m.Key == id })
		}
		return has(a.id) && has(b.id)
	}
	if !both(follow(t, "/v1/stream/all", both)) {
		t.Error("the admin stream does not show both clients")
	}
}
