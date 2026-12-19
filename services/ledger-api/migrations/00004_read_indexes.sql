-- +goose Up

-- For a client's transaction history, newest first, with the entries of each transaction.
CREATE INDEX ledger_txns_client_idx ON ledger_txns (client_id, created_at DESC);
CREATE INDEX ledger_entries_txn_idx ON ledger_entries (txn_id);
