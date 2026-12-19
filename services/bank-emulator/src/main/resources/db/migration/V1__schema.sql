CREATE TABLE payments (
  id             UUID PRIMARY KEY,   -- chosen by the caller, so it doubles as the idempotency key
  reference      TEXT NOT NULL,      -- the caller's client ID
  payee          TEXT NOT NULL,
  amount_cents   BIGINT NOT NULL CHECK (amount_cents > 0),
  status         TEXT NOT NULL DEFAULT 'accepted' CHECK (status IN ('accepted','settled','returned')),
  reason         TEXT,               -- only set when returned
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  settle_at      TIMESTAMPTZ NOT NULL,
  next_notify_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  notified_at    TIMESTAMPTZ
);
CREATE INDEX payments_undecided_idx ON payments (settle_at) WHERE status = 'accepted';
CREATE INDEX payments_unnotified_idx ON payments (next_notify_at) WHERE notified_at IS NULL;

-- "Return this client's next N payments": how tests and demos trigger a failure on demand.
CREATE TABLE return_rules (
  reference TEXT PRIMARY KEY,
  remaining INT NOT NULL CHECK (remaining >= 0)
);
