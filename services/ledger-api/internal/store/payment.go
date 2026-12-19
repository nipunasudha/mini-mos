package store

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/ledger"
	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/outbox"
)

type paymentResponse struct {
	PaymentID   uuid.UUID `json:"payment_id"`
	BillID      uuid.UUID `json:"bill_id"`
	Pot         string    `json:"pot"`
	AmountCents int64     `json:"amount_cents"`
	Status      string    `json:"status"`
}

// paymentsTopic carries all payment event types. One topic, not one per type: Kafka only
// keeps order within a partition, and "requested" must stay ahead of "settled".
const paymentsTopic = "payments"

// paymentEvent is the `data` of every event on the payments topic. The events only announce
// a change that is already in the ledger; nothing pays or refunds because of one.
type paymentEvent struct {
	PaymentID   uuid.UUID `json:"payment_id"`
	BillID      uuid.UUID `json:"bill_id"`
	Pot         string    `json:"pot"`
	Payee       string    `json:"payee"`
	AmountCents int64     `json:"amount_cents"`
	Reason      string    `json:"reason,omitempty"` // only for payment.returned
}

// Pay takes a bill's money out of its pot and records a pending payment, once per
// idempotency key and with at most one live payment per bill. The bank is not called here:
// the sender in internal/bank does that, and ApplyBankResult finishes the payment.
// The request has no body, so the "request" we hash is the bill ID.
func (s *Store) Pay(ctx context.Context, billID uuid.UUID, key string) (Result, error) {
	return s.idempotent(ctx, "payment:"+billID.String(), key, Hash(billID.String()), func(tx pgx.Tx) (Result, error) {
		var clientID, pot, payee, status string
		var amount int64
		err := tx.QueryRow(ctx,
			`SELECT client_id, pot, payee, amount_cents, status FROM bills WHERE id = $1 FOR UPDATE`, billID).
			Scan(&clientID, &pot, &payee, &amount, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return Result{}, reject(http.StatusNotFound, "bill_not_found", "no such bill")
		}
		if err != nil {
			return Result{}, err
		}
		if status == "paid" {
			// Returned as a normal Result, so the 409 IS stored and a retried key replays it.
			return Result{Status: http.StatusConflict, Err: "bill_already_paid",
				Body: errBody("bill_already_paid", "bill is already paid")}, nil
		}
		if status == "processing" {
			// A rejection, so the key is NOT stored: if the bank returns the payment, this changes.
			return Result{}, reject(http.StatusConflict, "payment_in_progress", "a payment for this bill is with the bank")
		}

		var balance int64
		err = tx.QueryRow(ctx, `SELECT balance_cents FROM accounts WHERE id = $1 FOR UPDATE`,
			ledger.AccountID(clientID, pot)).Scan(&balance)
		if err != nil {
			return Result{}, err
		}
		if balance < amount {
			// Rejection rolls back the key too, so a retry works once money arrives.
			body, _ := json.Marshal(map[string]any{
				"error": "insufficient_funds", "pot": pot, "needed_cents": amount, "available_cents": balance})
			return Result{}, &Rejection{http.StatusConflict, "insufficient_funds", body}
		}

		txnID, err := postTxn(ctx, tx, "payment", clientID, ledger.PaymentEntries(clientID, pot, amount))
		if err != nil {
			return Result{}, err
		}
		paymentID := uuid.New()
		_, err = tx.Exec(ctx, `INSERT INTO payments (id, bill_id, txn_id, amount_cents, status) VALUES ($1, $2, $3, $4, 'pending')`,
			paymentID, billID, txnID, amount)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			// Backstop: one live payment per bill. Unreachable while the bill row is locked,
			// but it must still answer correctly if someone ever removes that lock.
			return Result{}, reject(http.StatusConflict, "payment_in_progress", "bill already has a live payment")
		}
		if err != nil {
			return Result{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE bills SET status = 'processing' WHERE id = $1`, billID); err != nil {
			return Result{}, err
		}
		event := paymentEvent{PaymentID: paymentID, BillID: billID, Pot: pot, Payee: payee, AmountCents: amount}
		if err := outbox.Insert(ctx, tx, paymentsTopic, "payment.requested", clientID, event); err != nil {
			return Result{}, err
		}

		body, err := json.Marshal(paymentResponse{paymentID, billID, pot, amount, "pending"})
		return Result{Status: http.StatusCreated, Body: body}, err
	})
}
