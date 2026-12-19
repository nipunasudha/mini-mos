package store

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/ledger"
	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/outbox"
)

// OutgoingPayment is what the bank needs to know about one payment.
type OutgoingPayment struct {
	ID          uuid.UUID
	ClientID    string
	Payee       string
	AmountCents int64
}

// UnsentPayments lists payments the bank has not accepted yet, oldest first.
func (s *Store) UnsentPayments(ctx context.Context, limit int) ([]uuid.UUID, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id FROM payments WHERE status = 'pending' AND sent_at IS NULL ORDER BY created_at LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// SendPayment hands one payment to send and marks it sent if send succeeds. The payment row
// stays locked during the call so two replicas do not send it at once, but no pot or bill is
// locked, so a slow bank never blocks a client. If we crash after the bank accepted, the
// payment is sent again with the same ID, which the bank treats as a repeat.
func (s *Store) SendPayment(ctx context.Context, id uuid.UUID, send func(OutgoingPayment) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // no-op after Commit

	p := OutgoingPayment{ID: id}
	event := paymentEvent{PaymentID: id}
	err = tx.QueryRow(ctx,
		`SELECT b.client_id, b.payee, p.amount_cents, b.id, b.pot FROM payments p JOIN bills b ON b.id = p.bill_id
		 WHERE p.id = $1 AND p.status = 'pending' AND p.sent_at IS NULL
		 FOR UPDATE OF p SKIP LOCKED`, id).Scan(&p.ClientID, &p.Payee, &p.AmountCents, &event.BillID, &event.Pot)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // another replica has it, or it is already sent
	}
	if err != nil {
		return err
	}
	if err := send(p); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE payments SET sent_at = now() WHERE id = $1`, id); err != nil {
		return err
	}
	// If we crash before this commits, the bank's result can arrive first and this event is
	// never written. Readers must not rely on seeing it.
	event.Payee, event.AmountCents = p.Payee, p.AmountCents
	if err := outbox.Insert(ctx, tx, paymentsTopic, "payment.sent", p.ClientID, event); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// OldestPendingSeconds is the age of the oldest payment without a result, 0 if there is none.
func (s *Store) OldestPendingSeconds(ctx context.Context) (float64, error) {
	var secs float64
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(extract(epoch FROM now() - min(created_at)), 0)::float8 FROM payments WHERE status = 'pending'`).Scan(&secs)
	return secs, err
}

// BankResult is the bank's webhook body.
type BankResult struct {
	PaymentID uuid.UUID `json:"payment_id"`
	Result    string    `json:"result"` // settled or returned
	Reason    string    `json:"reason"` // only for returned
}

// ApplyBankResult finishes a payment. The bank repeats a result until we answer, so the
// same result twice changes nothing. A different result for a finished payment is refused.
func (s *Store) ApplyBankResult(ctx context.Context, r BankResult) (Result, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback(ctx) // no-op after Commit

	var billID uuid.UUID
	var amount int64
	var status string
	err = tx.QueryRow(ctx, `SELECT bill_id, amount_cents, status FROM payments WHERE id = $1 FOR UPDATE`, r.PaymentID).
		Scan(&billID, &amount, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{Status: http.StatusNotFound, Err: "payment_not_found",
			Body: errBody("payment_not_found", "no such payment")}, nil
	}
	if err != nil {
		return Result{}, err
	}
	body, _ := json.Marshal(map[string]string{"payment_id": r.PaymentID.String(), "status": r.Result})
	if status == r.Result {
		return Result{Status: http.StatusOK, Body: body, Replayed: true}, nil
	}
	if status != "pending" {
		// Somebody's books are wrong. Never move money on it; a person has to look.
		slog.Error("bank sent a conflicting result", "payment_id", r.PaymentID, "have", status, "got", r.Result)
		return Result{Status: http.StatusConflict, Err: "conflicting_result",
			Body: errBody("conflicting_result", "payment is already "+status)}, nil
	}

	// Bill first, then pot: the same lock order as Pay, so the two cannot deadlock.
	var clientID, pot, payee string
	if err := tx.QueryRow(ctx, `SELECT client_id, pot, payee FROM bills WHERE id = $1 FOR UPDATE`, billID).Scan(&clientID, &pot, &payee); err != nil {
		return Result{}, err
	}
	kind, billStatus, entries := "settlement", "paid", ledger.SettlementEntries(amount)
	if r.Result == "returned" {
		// Back to scheduled: bill-scheduler tries again on the client's next deposit.
		kind, billStatus, entries = "return", "scheduled", ledger.ReturnEntries(clientID, pot, amount)
	}
	txnID, err := postTxn(ctx, tx, kind, clientID, entries)
	if err != nil {
		return Result{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE payments SET status = $2, return_reason = nullif($3, ''), result_txn_id = $4 WHERE id = $1`,
		r.PaymentID, r.Result, r.Reason, txnID); err != nil {
		return Result{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE bills SET status = $2 WHERE id = $1`, billID, billStatus); err != nil {
		return Result{}, err
	}
	event := paymentEvent{PaymentID: r.PaymentID, BillID: billID, Pot: pot, Payee: payee, AmountCents: amount}
	if r.Result == "returned" {
		event.Reason = r.Reason
	}
	if err := outbox.Insert(ctx, tx, paymentsTopic, "payment."+r.Result, clientID, event); err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	slog.Info("payment finished", "payment_id", r.PaymentID, "bill_id", billID, "result", r.Result, "reason", r.Reason)
	return Result{Status: http.StatusOK, Body: body}, nil
}
