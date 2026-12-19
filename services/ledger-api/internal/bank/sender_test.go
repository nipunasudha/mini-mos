package bank

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/metrics"
	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/store"
)

// fakeQueue stands in for the payments table.
type fakeQueue struct {
	unsent  []uuid.UUID
	crashes int // how many times to "crash" after the bank accepted but before saving that
}

func (q *fakeQueue) UnsentPayments(context.Context, int) ([]uuid.UUID, error) {
	return slices.Clone(q.unsent), nil
}

func (q *fakeQueue) SendPayment(_ context.Context, id uuid.UUID, send func(store.OutgoingPayment) error) error {
	if err := send(store.OutgoingPayment{ID: id, ClientID: "c-1", Payee: "Telco", AmountCents: 4500}); err != nil {
		return err
	}
	if q.crashes > 0 {
		q.crashes--
		return context.DeadlineExceeded
	}
	q.unsent = slices.DeleteFunc(q.unsent, func(x uuid.UUID) bool { return x == id })
	return nil
}

func (q *fakeQueue) OldestPendingSeconds(context.Context) (float64, error) { return 0, nil }

// newSender returns a sender wired to a fake bank that answers with status(paymentID),
// and the list of payment IDs the bank received.
func newSender(t *testing.T, q *fakeQueue, status func(id string) int) (*Sender, *[]string) {
	t.Helper()
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if r.Method != http.MethodPost || r.URL.Path != "/v1/payments" {
			t.Errorf("bank got %s %s", r.Method, r.URL.Path)
		}
		if body["reference"] != "c-1" || body["payee"] != "Telco" || body["amount_cents"] != 4500.0 {
			t.Errorf("bank got body %v", body)
		}
		id, _ := body["payment_id"].(string)
		got = append(got, id)
		w.WriteHeader(status(id))
	}))
	t.Cleanup(srv.Close)
	return &Sender{Queue: q, Bank: NewClient(srv.URL), Metrics: metrics.New(), Interval: time.Hour}, &got
}

func TestBankDownStopsTheTickAndLaterRetries(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	q := &fakeQueue{unsent: []uuid.UUID{a, b}}
	status := 503
	s, got := newSender(t, q, func(string) int { return status })

	s.tick(context.Background())
	if len(*got) != 1 {
		t.Fatalf("bank got %d requests, want 1: a bank that is down should not be hit for every payment", len(*got))
	}
	status = 202
	s.tick(context.Background())
	if len(q.unsent) != 0 {
		t.Errorf("%d payments still unsent after the bank came back", len(q.unsent))
	}
}

func TestRefusedPaymentDoesNotBlockTheNext(t *testing.T) {
	bad, good := uuid.New(), uuid.New()
	q := &fakeQueue{unsent: []uuid.UUID{bad, good}}
	s, _ := newSender(t, q, func(id string) int {
		if id == bad.String() {
			return 422
		}
		return 202
	})
	s.tick(context.Background())
	if len(q.unsent) != 1 || q.unsent[0] != bad {
		t.Errorf("unsent = %v, want only the refused payment %v", q.unsent, bad)
	}
}

func TestResendUsesTheSamePaymentID(t *testing.T) {
	id := uuid.New()
	q := &fakeQueue{unsent: []uuid.UUID{id}, crashes: 1}
	first := true
	s, got := newSender(t, q, func(string) int {
		if first {
			first = false
			return 202
		}
		return 200 // the bank recognises the repeat
	})
	s.tick(context.Background())
	s.tick(context.Background())
	if want := []string{id.String(), id.String()}; !slices.Equal(*got, want) {
		t.Errorf("bank got %v, want %v", *got, want)
	}
	if len(q.unsent) != 0 {
		t.Error("payment still unsent")
	}
}
