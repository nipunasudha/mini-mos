//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// paymentEvents returns the client's events on the payments topic, oldest first.
func paymentEvents(t *testing.T, clientID string) (types []string, data []paymentEvent) {
	t.Helper()
	rows, err := testPool.Query(context.Background(),
		`SELECT payload->>'type', payload->'data' FROM outbox
		 WHERE topic = 'payments' AND msg_key = $1 AND payload->>'client_id' = $1 ORDER BY id`, clientID)
	if err != nil {
		t.Fatal(err)
	}
	var typ string
	var d paymentEvent
	if _, err := pgx.ForEachRow(rows, []any{&typ, &d}, func() error {
		types, data = append(types, typ), append(data, d)
		d = paymentEvent{} // reason is omitted when empty, so do not carry it over
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return types, data
}

func wantTypes(t *testing.T, clientID string, want ...string) {
	t.Helper()
	if got, _ := paymentEvents(t, clientID); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
}

func accept(OutgoingPayment) error { return nil }

func TestEachPaymentChangeWritesOneEvent(t *testing.T) {
	ctx := context.Background()
	clientID := newClient(t)
	deposit(t, clientID, "d1", 250000)
	wantTypes(t, clientID) // the deposit's own event is on another topic
	phone := firstBill(t, clientID, "phone")

	pay(t, phone.BillID, "p1")
	first := livePayment(t, phone.BillID)
	wantTypes(t, clientID, "payment.requested")

	if err := testStore.SendPayment(ctx, first, func(OutgoingPayment) error { return errors.New("bank down") }); err == nil {
		t.Fatal("want the bank's error")
	}
	wantTypes(t, clientID, "payment.requested") // a failed send changed nothing
	for range 2 {                               // the second call finds nothing to send
		if err := testStore.SendPayment(ctx, first, accept); err != nil {
			t.Fatal(err)
		}
	}
	wantTypes(t, clientID, "payment.requested", "payment.sent")

	bankSays(t, first, "returned", 200)
	bankSays(t, first, "returned", 200) // repeated
	bankSays(t, first, "settled", 409)  // contradicts
	wantTypes(t, clientID, "payment.requested", "payment.sent", "payment.returned")

	pay(t, phone.BillID, "p2")
	second := livePayment(t, phone.BillID)
	bankSays(t, second, "settled", 200) // the result can overtake payment.sent
	wantTypes(t, clientID, "payment.requested", "payment.sent", "payment.returned", "payment.requested", "payment.settled")

	_, data := paymentEvents(t, clientID)
	for i, id := range []uuid.UUID{first, first, first, second, second} {
		want := paymentEvent{PaymentID: id, BillID: phone.BillID, Pot: "phone", Payee: "Telco", AmountCents: 4500}
		if i == 2 {
			want.Reason = "account_closed"
		}
		if data[i] != want {
			t.Errorf("event %d = %+v, want %+v", i, data[i], want)
		}
	}
}

func TestRefusedAndReplayedPaymentsWriteNoEvent(t *testing.T) {
	ctx := context.Background()
	clientID := newClient(t)
	phone := firstBill(t, clientID, "phone")

	try := func(key, wantErr string, wantReplayed bool) {
		t.Helper()
		res, err := testStore.Pay(ctx, phone.BillID, key)
		if err != nil || res.Err != wantErr || res.Replayed != wantReplayed {
			t.Fatalf("pay %s: err=%v code=%q replayed=%v", key, err, res.Err, res.Replayed)
		}
	}
	try("p1", "insufficient_funds", false)
	wantTypes(t, clientID)

	deposit(t, clientID, "d1", 250000)
	pay(t, phone.BillID, "p1")
	try("p1", "", true)
	try("p2", "payment_in_progress", false)
	wantTypes(t, clientID, "payment.requested")

	bankSays(t, livePayment(t, phone.BillID), "settled", 200)
	try("p3", "bill_already_paid", false)
	wantTypes(t, clientID, "payment.requested", "payment.settled")
}

// The deposit event predates the payments topic; its topic and type must not have moved.
func TestDepositEventIsUnchanged(t *testing.T) {
	clientID := newClient(t)
	deposit(t, clientID, "d1", 250000)
	if n := count(t, `SELECT count(*) FROM outbox
		WHERE msg_key = $1 AND topic = 'deposits.allocated' AND payload->>'type' = 'deposits.allocated'`, clientID); n != 1 {
		t.Errorf("deposit events = %d, want 1", n)
	}
}
