package bank

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/metrics"
	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/store"
)

const batchSize = 100

// Queue is the part of the store the sender needs; tests use a fake.
type Queue interface {
	UnsentPayments(ctx context.Context, limit int) ([]uuid.UUID, error)
	SendPayment(ctx context.Context, id uuid.UUID, send func(store.OutgoingPayment) error) error
	OldestPendingSeconds(ctx context.Context) (float64, error)
}

type Sender struct {
	Queue    Queue
	Bank     *Client
	Metrics  *metrics.Metrics
	Interval time.Duration
}

// Run ticks until ctx is cancelled. As in the outbox relay, a tick that has started
// always finishes, so shutdown does not cut off a call to the bank.
func (s *Sender) Run(ctx context.Context) {
	t := time.NewTicker(s.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		tickCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		s.tick(tickCtx)
		cancel()
		s.refreshOldest(ctx)
	}
}

// tick offers every unsent payment to the bank once. Nothing here is fatal: whatever is
// not accepted stays unsent, and the next tick tries again.
func (s *Sender) tick(ctx context.Context) {
	ids, err := s.Queue.UnsentPayments(ctx, batchSize)
	if err != nil {
		slog.Error("list unsent payments failed", "err", err)
		return
	}
	for _, id := range ids {
		err := s.Queue.SendPayment(ctx, id, func(p store.OutgoingPayment) error { return s.Bank.Pay(ctx, p) })
		switch {
		case err == nil:
		case errors.Is(err, errRefused):
			// Our bug or the bank's, and only for this payment: carry on with the others.
			slog.Error("payment refused", "payment_id", id, "err", err)
		default:
			slog.Warn("could not send payment, will retry", "payment_id", id, "err", err)
			return
		}
	}
}

// refreshOldest has its own deadline for the same reason as the relay's pending count:
// the number matters most when the tick has just used up its time.
func (s *Sender) refreshOldest(parent context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 2*time.Second)
	defer cancel()
	secs, err := s.Queue.OldestPendingSeconds(ctx)
	if err != nil {
		slog.Error("oldest pending payment query failed", "err", err)
		return
	}
	s.Metrics.OldestPendingPayment.Set(secs)
}
