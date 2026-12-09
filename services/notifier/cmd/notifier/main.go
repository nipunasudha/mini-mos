package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/twmb/franz-go/pkg/kgo"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("notifier failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	brokers := strings.FieldsFunc(os.Getenv("KAFKA_BROKERS"), func(r rune) bool { return r == ',' || r == ' ' })
	if len(brokers) == 0 {
		return errors.New("KAFKA_BROKERS is required")
	}

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	n := newNotifier(slog.Default(), reg)

	// Ready once the group has assigned us partitions.
	var ready atomic.Bool
	setReady := func(v bool) func(context.Context, *kgo.Client, map[string][]int32) {
		return func(context.Context, *kgo.Client, map[string][]int32) { ready.Store(v) }
	}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(getenv("KAFKA_GROUP", "notifier")),
		kgo.ConsumeTopics("pots.shortfall"),
		// A brand-new group must see events produced before it started.
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.OnPartitionsAssigned(setReady(true)),
		kgo.OnPartitionsRevoked(setReady(false)),
		kgo.OnPartitionsLost(setReady(false)),
	)
	if err != nil {
		return err
	}
	defer client.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !ready.Load() {
			http.Error(w, "no partitions assigned", http.StatusServiceUnavailable)
		}
	})
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	srv := &http.Server{Addr: ":" + getenv("PORT", "8080"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	httpErr := make(chan error, 1)
	go func() { httpErr <- srv.ListenAndServe() }()

	var failing stuck
	for ctx.Err() == nil {
		select {
		case err := <-httpErr:
			return err
		default:
		}
		// Returns early (with no records) when ctx is cancelled.
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			break
		}
		fetches.EachError(func(t string, p int32, err error) {
			slog.Error("fetch failed", "topic", t, "partition", p, "error", err)
		})
		if d := failing.update(fetches.Err0() != nil, time.Now()); d > stuckAfter {
			return fmt.Errorf("every kafka fetch has failed for %s, exiting so a fresh client starts: %w",
				d.Round(time.Second), fetches.Err0())
		}
		if fetches.Err0() != nil && fetches.NumRecords() == 0 {
			time.Sleep(time.Second) // don't spin on an error that repeats at once
			continue
		}
		fetches.EachRecord(func(r *kgo.Record) {
			n.handle(r.Value)
			// Commit after handling, so a crash replays at most one record.
			if err := client.CommitRecords(context.WithoutCancel(ctx), r); err != nil {
				slog.Error("commit failed", "error", err)
			}
		})
	}

	slog.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(sctx)
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
