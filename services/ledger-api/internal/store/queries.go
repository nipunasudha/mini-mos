package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/ledger"
)

type Pot struct {
	Pot          string `json:"pot"`
	BalanceCents int64  `json:"balance_cents"`
}

type Bill struct {
	BillID      uuid.UUID `json:"bill_id"`
	Pot         string    `json:"pot"`
	Payee       string    `json:"payee"`
	AmountCents int64     `json:"amount_cents"`
	DueDate     string    `json:"due_date"`
	Status      string    `json:"status"`
	Attempt     int       `json:"attempt"` // payments the bank has returned so far
}

// Pots returns an empty list when the client does not exist (every client has pots).
func (s *Store) Pots(ctx context.Context, clientID string) ([]Pot, error) {
	rows, err := s.pool.Query(ctx, `SELECT pot, balance_cents FROM accounts WHERE client_id = $1 ORDER BY pot`, clientID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Pot])
}

// Bills lists a client's bills by due date. status "" means any; dueBefore nil
// means no date limit, otherwise bills due on or before that day.
func (s *Store) Bills(ctx context.Context, clientID, status string, dueBefore *time.Time) ([]Bill, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, pot, payee, amount_cents, to_char(due_date, 'YYYY-MM-DD'), status,
		        (SELECT count(*) FROM payments p WHERE p.bill_id = bills.id AND p.status = 'returned')
		 FROM bills
		 WHERE client_id = $1 AND ($2 = '' OR status = $2) AND ($3::date IS NULL OR due_date <= $3)
		 ORDER BY due_date, id`, clientID, status, dueBefore)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Bill])
}

func (s *Store) ClientExists(ctx context.Context, clientID string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM clients WHERE id = $1)`, clientID).Scan(&ok)
	return ok, err
}

type Client struct {
	ClientID  string    `json:"client_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Clients lists the 200 newest clients.
func (s *Store) Clients(ctx context.Context) ([]Client, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, created_at FROM clients ORDER BY created_at DESC, id LIMIT 200`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Client])
}

type Txn struct {
	TxnID     uuid.UUID      `json:"txn_id"`
	Kind      string         `json:"kind"` // deposit, payment, settlement or return
	CreatedAt time.Time      `json:"created_at"`
	Entries   []ledger.Entry `json:"entries"` // both sides, so they sum to zero
}

// Transactions lists a client's ledger transactions, newest first.
func (s *Store) Transactions(ctx context.Context, clientID string, limit int) ([]Txn, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, kind, created_at,
		        (SELECT json_agg(json_build_object('account_id', e.account_id, 'amount_cents', e.amount_cents) ORDER BY e.id)
		         FROM ledger_entries e WHERE e.txn_id = x.id)
		 FROM ledger_txns x WHERE client_id = $1 ORDER BY created_at DESC, id LIMIT $2`, clientID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Txn])
}

// State is what is waiting or in flight across all clients, and whether the books balance.
type State struct {
	Outbox struct {
		Unpublished              int64   `json:"unpublished"`
		OldestUnpublishedSeconds float64 `json:"oldest_unpublished_seconds"`
	} `json:"outbox"`
	Payments struct {
		Unsent               int64   `json:"unsent"`
		WithBank             int64   `json:"with_bank"`
		OldestPendingSeconds float64 `json:"oldest_pending_seconds"`
	} `json:"payments"`
	ClearingCents  int64 `json:"clearing_cents"`  // always the total of the pending payments
	UnbalancedTxns int64 `json:"unbalanced_txns"` // always 0
}

// State reads everything in one statement, so the numbers belong to the same moment.
// ponytail: the last two read all of ledger_entries; keep running totals if it grows large.
func (s *Store) State(ctx context.Context) (State, error) {
	var st State
	err := s.pool.QueryRow(ctx,
		`SELECT o.n, o.age, p.unsent, p.with_bank, p.age,
		        (SELECT coalesce(sum(amount_cents), 0)::bigint FROM ledger_entries WHERE account_id = $1),
		        (SELECT count(*) FROM (SELECT 1 FROM ledger_entries GROUP BY txn_id HAVING sum(amount_cents) <> 0) bad)
		 FROM (SELECT count(*) AS n, coalesce(extract(epoch FROM now() - min(created_at)), 0)::float8 AS age
		       FROM outbox WHERE published_at IS NULL) o,
		      (SELECT count(*) FILTER (WHERE sent_at IS NULL) AS unsent,
		              count(*) FILTER (WHERE sent_at IS NOT NULL) AS with_bank,
		              coalesce(extract(epoch FROM now() - min(created_at)), 0)::float8 AS age
		       FROM payments WHERE status = 'pending') p`, ledger.ClearingAccount).
		Scan(&st.Outbox.Unpublished, &st.Outbox.OldestUnpublishedSeconds,
			&st.Payments.Unsent, &st.Payments.WithBank, &st.Payments.OldestPendingSeconds,
			&st.ClearingCents, &st.UnbalancedTxns)
	return st, err
}
