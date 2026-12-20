// observer shows what the inside of mini-MOS is doing. It reads every Kafka topic and the
// state of the other services, and sends them to browsers as one live stream. It is
// read-only: it joins no consumer group, commits no offset and calls no endpoint that
// changes anything, so stopping it never affects a payment.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

var topics = []string{"deposits.allocated", "deposits.allocated.dlq", "pots.shortfall", "payments"}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("observer failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	brokers := strings.FieldsFunc(os.Getenv("KAFKA_BROKERS"), func(r rune) bool { return r == ',' || r == ' ' })
	ledgerURL, bankURL := os.Getenv("LEDGER_URL"), os.Getenv("BANK_URL")
	if len(brokers) == 0 || ledgerURL == "" || bankURL == "" {
		return errors.New("KAFKA_BROKERS, LEDGER_URL and BANK_URL are required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// No consumer group: every start reads the topics from the beginning into memory.
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumeTopics(topics...),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		return err
	}
	defer client.Close()
	adm := kadm.NewClient(client)

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	hub := newHub(reg)
	go (&Collector{LedgerURL: ledgerURL, BankURL: bankURL, Lag: kafkaLag(adm)}).Run(ctx, hub)

	// Not set until Kafka has told us how much there is to read.
	var progress atomic.Pointer[catchup]
	caughtUp := func() bool {
		p := progress.Load()
		return p != nil && p.done()
	}
	srv := &http.Server{
		Addr:              ":" + getenv("PORT", "8080"),
		Handler:           newMux(hub, caughtUp, reg),
		ReadHeaderTimeout: 5 * time.Second,
		// Streams never end by themselves, so they must stop when we are told to.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	httpErr := make(chan error, 1)
	go func() { httpErr <- srv.ListenAndServe() }()

	// The server is already up: Kafka can be minutes behind us after the cluster was paused,
	// and Kubernetes kills a pod that does not answer /healthz.
	ends, err := unread(ctx, adm)
	for err != nil {
		slog.Warn("kafka is not ready", "error", err)
		select {
		case <-ctx.Done():
			return nil
		case err := <-httpErr:
			return err
		case <-time.After(time.Second):
		}
		ends, err = unread(ctx, adm)
	}
	reading := newCatchup(ends)
	progress.Store(reading)
	slog.Info("observer started", "unread_partitions", len(ends))

	var failing stuck
	for ctx.Err() == nil {
		select {
		case err := <-httpErr:
			return err
		default:
		}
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
			hub.Publish(newMessage(r))
			reading.saw(r) // after Publish, so `ready` really means "all in the buffer"
		})
	}

	slog.Info("shutting down")
	sctx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return srv.Shutdown(sctx)
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
