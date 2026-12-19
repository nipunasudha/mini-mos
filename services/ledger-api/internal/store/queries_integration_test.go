//go:build integration

package store

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/ledger"
)

func TestTransactionsAreNewestFirstWithBothSides(t *testing.T) {
	ctx := context.Background()
	clientID := newClient(t)
	deposit(t, newClient(t), "d1", 1000) // somebody else's money must not show up
	deposit(t, clientID, "d1", 250000)
	phone := firstBill(t, clientID, "phone")
	pay(t, phone.BillID, "p1")
	bankSays(t, livePayment(t, phone.BillID), "settled", 200)

	txns, err := testStore.Transactions(ctx, clientID, 50)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, x := range txns {
		kinds = append(kinds, x.Kind)
		if x.CreatedAt.IsZero() || x.TxnID == uuid.Nil {
			t.Errorf("incomplete transaction %+v", x)
		}
		if sum := ledger.Sum(x.Entries); sum != 0 {
			t.Errorf("%s entries sum to %d", x.Kind, sum)
		}
	}
	if len(kinds) != 3 || kinds[0] != "settlement" || kinds[1] != "payment" || kinds[2] != "deposit" {
		t.Fatalf("kinds = %v", kinds)
	}
	want := []ledger.Entry{{AccountID: clientID + ":phone", AmountCents: -4500}, {AccountID: "external:clearing", AmountCents: 4500}}
	if got := txns[1].Entries; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("payment entries = %+v, want %+v", got, want)
	}

	if latest, err := testStore.Transactions(ctx, clientID, 1); err != nil || len(latest) != 1 || latest[0].Kind != "settlement" {
		t.Errorf("limit 1 = %+v, err=%v", latest, err)
	}
}

func TestClientsAreNewestFirst(t *testing.T) {
	first, second := newClient(t), newClient(t)
	clients, err := testStore.Clients(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(clients) < 2 || clients[0].ClientID != second || clients[1].ClientID != first || clients[0].Name != "Test" {
		t.Errorf("clients = %+v", clients)
	}
}

// The state covers the whole database, which other tests share, so this compares changes.
func TestStateFollowsAPayment(t *testing.T) {
	ctx := context.Background()
	state := func() State {
		t.Helper()
		st, err := testStore.State(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if st.UnbalancedTxns != 0 {
			t.Fatalf("unbalanced transactions: %d", st.UnbalancedTxns)
		}
		var pending int64
		if err := testPool.QueryRow(ctx, `SELECT coalesce(sum(amount_cents), 0)::bigint FROM payments WHERE status = 'pending'`).Scan(&pending); err != nil {
			t.Fatal(err)
		}
		if st.ClearingCents != pending {
			t.Fatalf("clearing = %d, but pending payments total %d", st.ClearingCents, pending)
		}
		return st
	}
	clientID := newClient(t)
	deposit(t, clientID, "d1", 250000)
	phone := firstBill(t, clientID, "phone")
	before := state()

	pay(t, phone.BillID, "p1")
	id := livePayment(t, phone.BillID)
	requested := state()
	if requested.Payments.Unsent != before.Payments.Unsent+1 || requested.ClearingCents != before.ClearingCents+4500 ||
		requested.Outbox.Unpublished != before.Outbox.Unpublished+1 || requested.Payments.OldestPendingSeconds <= 0 ||
		requested.Outbox.OldestUnpublishedSeconds <= 0 {
		t.Errorf("after the request: %+v, before: %+v", requested, before)
	}

	if err := testStore.SendPayment(ctx, id, accept); err != nil {
		t.Fatal(err)
	}
	sent := state()
	if sent.Payments.Unsent != before.Payments.Unsent || sent.Payments.WithBank != before.Payments.WithBank+1 {
		t.Errorf("after sending: %+v, before: %+v", sent, before)
	}

	bankSays(t, id, "settled", 200)
	settled := state()
	if settled.Payments.WithBank != before.Payments.WithBank || settled.ClearingCents != before.ClearingCents {
		t.Errorf("after settling: %+v, before: %+v", settled, before)
	}
}

// The check itself must work: a broken ledger has to be visible.
func TestStateCountsUnbalancedTransactions(t *testing.T) {
	ctx := context.Background()
	clientID := newClient(t)
	txnID := uuid.New()
	if _, err := testPool.Exec(ctx, `INSERT INTO ledger_txns (id, kind, client_id) VALUES ($1, 'deposit', $2)`, txnID, clientID); err != nil {
		t.Fatal(err)
	}
	if _, err := testPool.Exec(ctx, `INSERT INTO ledger_entries (txn_id, account_id, amount_cents) VALUES ($1, 'external:income', -1)`, txnID); err != nil {
		t.Fatal(err)
	}
	defer func() { // the other tests expect a balanced ledger
		_, _ = testPool.Exec(ctx, `DELETE FROM ledger_entries WHERE txn_id = $1`, txnID)
	}()
	st, err := testStore.State(ctx)
	if err != nil || st.UnbalancedTxns != 1 {
		t.Errorf("unbalanced = %d, want 1 (err=%v)", st.UnbalancedTxns, err)
	}
}
