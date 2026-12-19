//go:build integration

package store

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// pay starts a payment and fails the test unless it is accepted.
func pay(t *testing.T, billID uuid.UUID, key string) {
	t.Helper()
	res, err := testStore.Pay(context.Background(), billID, key)
	if err != nil || res.Status != 201 || res.Replayed {
		t.Fatalf("pay: err=%v status=%d replayed=%v body=%s", err, res.Status, res.Replayed, res.Body)
	}
}

// livePayment is the bill's payment that has not been returned; the index allows only one.
func livePayment(t *testing.T, billID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := testPool.QueryRow(context.Background(),
		`SELECT id FROM payments WHERE bill_id = $1 AND status <> 'returned'`, billID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func bankSays(t *testing.T, paymentID uuid.UUID, result string, wantStatus int) Result {
	t.Helper()
	reason := ""
	if result == "returned" {
		reason = "account_closed"
	}
	res, err := testStore.ApplyBankResult(context.Background(), BankResult{paymentID, result, reason})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != wantStatus {
		t.Fatalf("bank result %s: status=%d, want %d: %s", result, res.Status, wantStatus, res.Body)
	}
	return res
}

// bill re-reads one bill through the same query the API uses.
func getBill(t *testing.T, clientID string, id uuid.UUID) Bill {
	t.Helper()
	bills, err := testStore.Bills(context.Background(), clientID, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bills {
		if b.BillID == id {
			return b
		}
	}
	t.Fatalf("bill %s not found", id)
	return Bill{}
}

// moved is the sum of one client's entries on an external account.
func moved(t *testing.T, clientID, account string) int {
	t.Helper()
	return count(t, `SELECT coalesce(sum(e.amount_cents), 0) FROM ledger_entries e
		JOIN ledger_txns x ON x.id = e.txn_id WHERE x.client_id = $1 AND e.account_id = $2`, clientID, account)
}

func TestSettledPayment(t *testing.T) {
	clientID := newClient(t)
	deposit(t, clientID, "d1", 250000)
	phone := firstBill(t, clientID, "phone") // 4500, and the pot holds 5000

	pay(t, phone.BillID, "p1")
	if b := getBill(t, clientID, phone.BillID); b.Status != "processing" || b.Attempt != 0 {
		t.Fatalf("after pay: %+v", b)
	}
	if got := potBalances(t, clientID)["phone"]; got != 500 {
		t.Errorf("pot while in flight = %d, want 500 (money must be held at once)", got)
	}
	if c, p := moved(t, clientID, "external:clearing"), moved(t, clientID, "external:payees"); c != 4500 || p != 0 {
		t.Errorf("in flight: clearing=%d payees=%d, want 4500 and 0", c, p)
	}

	id := livePayment(t, phone.BillID)
	bankSays(t, id, "settled", 200)
	bankSays(t, id, "settled", 200) // the bank may repeat itself
	if b := getBill(t, clientID, phone.BillID); b.Status != "paid" {
		t.Errorf("bill status = %s, want paid", b.Status)
	}
	if c, p := moved(t, clientID, "external:clearing"), moved(t, clientID, "external:payees"); c != 0 || p != 4500 {
		t.Errorf("settled: clearing=%d payees=%d, want 0 and 4500", c, p)
	}

	// The bank changing its mind is refused, and no money moves.
	if res := bankSays(t, id, "returned", 409); res.Err != "conflicting_result" {
		t.Errorf("err = %q", res.Err)
	}
	if got := potBalances(t, clientID)["phone"]; got != 500 {
		t.Errorf("pot = %d, want 500", got)
	}
	assertEntriesBalance(t, clientID)
}

func TestReturnedPaymentRefundsThePotAndCanBePaidAgain(t *testing.T) {
	clientID := newClient(t)
	deposit(t, clientID, "d1", 250000)
	phone := firstBill(t, clientID, "phone")

	pay(t, phone.BillID, "p1")
	first := livePayment(t, phone.BillID)
	bankSays(t, first, "returned", 200)
	bankSays(t, first, "returned", 200) // repeated: must not refund twice
	if got := potBalances(t, clientID)["phone"]; got != 5000 {
		t.Errorf("pot after return = %d, want 5000", got)
	}
	if b := getBill(t, clientID, phone.BillID); b.Status != "scheduled" || b.Attempt != 1 {
		t.Fatalf("after return: %+v", b)
	}
	if n := count(t, `SELECT count(*) FROM payments WHERE id = $1 AND return_reason = 'account_closed'`, first); n != 1 {
		t.Error("return reason was not stored")
	}

	pay(t, phone.BillID, "p2")
	second := livePayment(t, phone.BillID)
	// A late repeat about the first payment must not touch the second one.
	bankSays(t, first, "returned", 200)
	if b := getBill(t, clientID, phone.BillID); b.Status != "processing" {
		t.Errorf("status = %s, want processing", b.Status)
	}
	bankSays(t, second, "settled", 200)
	if b := getBill(t, clientID, phone.BillID); b.Status != "paid" {
		t.Errorf("status = %s, want paid", b.Status)
	}
	if got := potBalances(t, clientID)["phone"]; got != 500 {
		t.Errorf("pot = %d, want 500", got)
	}
	if c := moved(t, clientID, "external:clearing"); c != 0 {
		t.Errorf("clearing = %d, want 0 once nothing is in flight", c)
	}
	assertEntriesBalance(t, clientID)
}

func TestBillInFlightCannotBePaidAgain(t *testing.T) {
	clientID := newClient(t)
	deposit(t, clientID, "d1", 250000)
	phone := firstBill(t, clientID, "phone")
	pay(t, phone.BillID, "p1")

	res, err := testStore.Pay(context.Background(), phone.BillID, "p2")
	if err != nil || res.Status != 409 || res.Err != "payment_in_progress" {
		t.Fatalf("err=%v status=%d code=%q", err, res.Status, res.Err)
	}
	// The answer may change, so the key must not be stored: after a return p2 really pays.
	bankSays(t, livePayment(t, phone.BillID), "returned", 200)
	pay(t, phone.BillID, "p2")

	// Even code that ignored the bill status could not add a second live payment.
	_, err = testPool.Exec(context.Background(), `INSERT INTO payments (id, bill_id, txn_id, amount_cents, status)
		SELECT gen_random_uuid(), bill_id, txn_id, amount_cents, 'pending' FROM payments WHERE id = $1`,
		livePayment(t, phone.BillID))
	if err == nil {
		t.Fatal("the database accepted a second live payment for one bill")
	}
}

func TestResultForUnknownPayment(t *testing.T) {
	if res := bankSays(t, uuid.New(), "settled", 404); res.Err != "payment_not_found" {
		t.Errorf("err = %q", res.Err)
	}
}

func TestSendingMarksAPaymentOnlyWhenTheBankAcceptsIt(t *testing.T) {
	ctx := context.Background()
	clientID := newClient(t)
	deposit(t, clientID, "d1", 250000)
	phone := firstBill(t, clientID, "phone")
	pay(t, phone.BillID, "p1")
	id := livePayment(t, phone.BillID)

	unsent := func() bool {
		ids, err := testStore.UnsentPayments(ctx, 1000)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range ids {
			if x == id {
				return true
			}
		}
		return false
	}

	down := errors.New("bank down")
	if err := testStore.SendPayment(ctx, id, func(OutgoingPayment) error { return down }); !errors.Is(err, down) {
		t.Fatalf("err = %v, want the bank's error", err)
	}
	if !unsent() {
		t.Fatal("a failed send must stay unsent")
	}

	var got OutgoingPayment
	if err := testStore.SendPayment(ctx, id, func(p OutgoingPayment) error { got = p; return nil }); err != nil {
		t.Fatal(err)
	}
	if want := (OutgoingPayment{id, clientID, "Telco", 4500}); got != want {
		t.Errorf("sent %+v, want %+v", got, want)
	}
	if unsent() {
		t.Error("an accepted payment must not be sent again")
	}
	if err := testStore.SendPayment(ctx, id, func(OutgoingPayment) error { t.Error("sent twice"); return nil }); err != nil {
		t.Fatal(err)
	}
}
