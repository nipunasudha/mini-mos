package main

import (
	"encoding/json"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
)

// The shape bill-scheduler publishes to pots.shortfall (spec section 6).
type event struct {
	ClientID string `json:"client_id"`
	Data     struct {
		Pot            string `json:"pot"`
		Payee          string `json:"payee"`
		DueDate        string `json:"due_date"`
		NeededCents    int64  `json:"needed_cents"`
		AvailableCents int64  `json:"available_cents"`
	} `json:"data"`
}

type notifier struct {
	log        *slog.Logger
	shortfalls *prometheus.CounterVec
	badEvents  prometheus.Counter
}

func newNotifier(log *slog.Logger, reg prometheus.Registerer) *notifier {
	n := &notifier{
		log: log,
		shortfalls: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "notifier_shortfalls_total", Help: "Shortfall events notified, by pot.",
		}, []string{"pot"}),
		badEvents: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "notifier_bad_events_total", Help: "Records that could not be decoded.",
		}),
	}
	reg.MustRegister(n.shortfalls, n.badEvents)
	return n
}

// handle never fails: the only output is a log line, so there is nothing to
// retry. A record that can't be decoded is logged and counted, and the caller
// commits it anyway; redelivering the same bytes would fail the same way.
func (n *notifier) handle(value []byte) {
	var ev event
	if err := json.Unmarshal(value, &ev); err != nil {
		n.badEvents.Inc()
		n.log.Error("bad shortfall event", "error", err)
		return
	}
	d := ev.Data
	n.shortfalls.WithLabelValues(d.Pot).Inc()
	n.log.Warn("pot shortfall", "client_id", ev.ClientID, "pot", d.Pot, "payee", d.Payee,
		"due_date", d.DueDate, "short_by_cents", d.NeededCents-d.AvailableCents)
}
