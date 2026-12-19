-- +goose Up

-- A payment is now sent to a bank and finished later, when the bank reports the result.
ALTER TABLE bills DROP CONSTRAINT bills_status_check,
  ADD CONSTRAINT bills_status_check CHECK (status IN ('scheduled','processing','paid'));
ALTER TABLE ledger_txns DROP CONSTRAINT ledger_txns_kind_check,
  ADD CONSTRAINT ledger_txns_kind_check CHECK (kind IN ('deposit','payment','settlement','return'));

-- Holds money that has left a pot but has not reached the payee. SUM of its entries is
-- the money in flight. Like the other external accounts, its balance_cents never changes.
INSERT INTO accounts (id, is_external) VALUES ('external:clearing', true);

-- The default is 'settled', not 'pending': that is right for the rows already here, and for
-- old pods that still insert payments the old way during a rolling update.
ALTER TABLE payments
  ADD COLUMN status        TEXT NOT NULL DEFAULT 'settled' CHECK (status IN ('pending','settled','returned')),
  ADD COLUMN sent_at       TIMESTAMPTZ,                       -- NULL until the bank accepts it
  ADD COLUMN return_reason TEXT,
  ADD COLUMN result_txn_id UUID REFERENCES ledger_txns(id);   -- the settlement or the return

-- Backstop, as before: a bill is paid once. A returned payment no longer counts, so the
-- bill can be tried again.
ALTER TABLE payments DROP CONSTRAINT payments_bill_id_key;
CREATE UNIQUE INDEX payments_one_live_per_bill_idx ON payments (bill_id) WHERE status <> 'returned';

CREATE INDEX payments_bill_idx ON payments (bill_id);
CREATE INDEX payments_pending_idx ON payments (created_at) WHERE status = 'pending';
