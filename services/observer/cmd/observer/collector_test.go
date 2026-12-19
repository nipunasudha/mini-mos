package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func service(t *testing.T, ready int, state string) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(ready) })
	mux.HandleFunc("/v1/admin/state", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(state)) })
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s.URL
}

func status(st State, name string) string {
	for _, c := range st.Components {
		if c.Name == name {
			return c.Status
		}
	}
	return "missing"
}

func lagOf(members int) func(context.Context) ([]Consumer, error) {
	return func(context.Context) ([]Consumer, error) {
		return []Consumer{{Group: "bill-scheduler", Members: members}, {Group: "notifier", Members: 1}}, nil
	}
}

func TestCollectAllUp(t *testing.T) {
	c := &Collector{LedgerURL: service(t, 200, `{"clearing_cents":1}`), BankURL: service(t, 200, `{"payments":[]}`), Lag: lagOf(2)}
	st := c.Collect(context.Background())
	for _, name := range []string{"ledger-api", "bank-emulator", "kafka", "bill-scheduler", "notifier"} {
		if got := status(st, name); got != statusUp {
			t.Errorf("%s = %s", name, got)
		}
	}
	if string(st.Ledger) != `{"clearing_cents":1}` || string(st.Bank) != `{"payments":[]}` || len(st.Consumers) != 2 {
		t.Errorf("state = %+v", st)
	}
}

func TestOneFailingSourceDoesNotHideTheOthers(t *testing.T) {
	gone := httptest.NewServer(nil)
	gone.Close()
	hung := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(hung.Close)
	good := service(t, 200, `{}`)

	t.Run("bank down", func(t *testing.T) {
		st := (&Collector{LedgerURL: good, BankURL: gone.URL, Lag: lagOf(0)}).Collect(context.Background())
		if status(st, "bank-emulator") != statusDown || st.Bank != nil || status(st, "ledger-api") != statusUp ||
			status(st, "bill-scheduler") != statusDown || status(st, "notifier") != statusUp {
			t.Errorf("state = %+v", st)
		}
	})
	t.Run("ledger hangs", func(t *testing.T) {
		start := time.Now()
		st := (&Collector{LedgerURL: hung.URL, BankURL: good, Lag: lagOf(1)}).Collect(context.Background())
		if d := time.Since(start); d > 2*sourceTimeout {
			t.Errorf("took %s", d)
		}
		if status(st, "ledger-api") != statusDown || status(st, "bank-emulator") != statusUp {
			t.Errorf("state = %+v", st)
		}
	})
	t.Run("not ready but answering", func(t *testing.T) {
		st := (&Collector{LedgerURL: service(t, 503, `{}`), BankURL: good, Lag: lagOf(1)}).Collect(context.Background())
		if status(st, "ledger-api") != statusDown {
			t.Errorf("state = %+v", st)
		}
	})
	t.Run("kafka down", func(t *testing.T) {
		st := (&Collector{LedgerURL: good, BankURL: good, Lag: func(context.Context) ([]Consumer, error) {
			return nil, errors.New("no broker")
		}}).Collect(context.Background())
		// Without Kafka we cannot know whether the consumers are alive, so do not claim they are down.
		if status(st, "kafka") != statusDown || status(st, "notifier") != statusUnknown || status(st, "ledger-api") != statusUp {
			t.Errorf("state = %+v", st)
		}
	})
}

func TestNothingIsCollectedWhileNobodyWatches(t *testing.T) {
	h := testHub()
	calls := 0
	c := &Collector{LedgerURL: "http://127.0.0.1:1", BankURL: "http://127.0.0.1:1", Lag: func(context.Context) ([]Consumer, error) {
		calls++
		return nil, nil
	}}
	c.tick(context.Background(), h)
	if calls != 0 {
		t.Fatal("collected with no subscribers")
	}
	_, s := h.Subscribe(Scope{All: true})
	c.tick(context.Background(), h)
	if calls != 1 || len(s.frames) != 1 {
		t.Errorf("calls=%d frames=%d, want 1 and 1", calls, len(s.frames))
	}
}
