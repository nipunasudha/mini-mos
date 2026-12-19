package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
)

const (
	collectInterval = 2 * time.Second
	sourceTimeout   = time.Second

	statusUp      = "up"
	statusDown    = "down"
	statusUnknown = "unknown"
)

var groups = []string{"bill-scheduler", "notifier"}

// State is everything the admin may see. A new field stays hidden from clients until it is
// also added to ClientState.
type State struct {
	At         time.Time       `json:"at"`
	Components []Component     `json:"components"`
	Consumers  []Consumer      `json:"consumers"`
	Ledger     json.RawMessage `json:"ledger"` // ledger-api's own state, null if it did not answer
	Bank       json.RawMessage `json:"bank"`   // bank-emulator's own state, null if it did not answer
}

// ClientState is the part that says nothing about other clients or their money.
type ClientState struct {
	At                time.Time   `json:"at"`
	Components        []Component `json:"components"`
	Consumers         []Consumer  `json:"consumers"`
	OutboxUnpublished *int64      `json:"outbox_unpublished"`
}

type Component struct {
	Name   string `json:"name"`
	Status string `json:"status"` // up, down or unknown
}

// Consumer is one consumer group and how far behind it is.
type Consumer struct {
	Group      string      `json:"group"`
	Members    int         `json:"members"`
	Lag        int64       `json:"lag"`
	Partitions []Partition `json:"partitions"`
}

type Partition struct {
	Topic     string `json:"topic"`
	Partition int32  `json:"partition"`
	Committed int64  `json:"committed"` // -1: nothing committed yet
	End       int64  `json:"end"`
	Lag       int64  `json:"lag"`
}

func (s State) forClients() ClientState {
	var ledger struct {
		Outbox struct {
			Unpublished *int64 `json:"unpublished"`
		} `json:"outbox"`
	}
	_ = json.Unmarshal(s.Ledger, &ledger) // no answer from the ledger leaves it nil, shown as unknown
	return ClientState{At: s.At, Components: s.Components, Consumers: s.Consumers, OutboxUnpublished: ledger.Outbox.Unpublished}
}

type Collector struct {
	LedgerURL string
	BankURL   string
	Lag       func(context.Context) ([]Consumer, error)
}

func (c *Collector) Run(ctx context.Context, h *Hub) {
	t := time.NewTicker(collectInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.tick(ctx, h)
		}
	}
}

// tick does nothing while nobody is watching: the ledger's numbers are not free to compute.
func (c *Collector) tick(ctx context.Context, h *Hub) {
	if h.Subscribers() > 0 {
		h.PublishState(c.Collect(ctx))
	}
}

// Collect asks every source at once. A source that fails is shown as down; the others still count.
func (c *Collector) Collect(ctx context.Context) State {
	ctx, cancel := context.WithTimeout(ctx, sourceTimeout)
	defer cancel()
	var (
		wg                       sync.WaitGroup
		ledgerStatus, bankStatus string
		ledger, bank             json.RawMessage
		consumers                []Consumer
		lagErr                   error
	)
	wg.Go(func() { ledgerStatus = readiness(ctx, c.LedgerURL) })
	wg.Go(func() { bankStatus = readiness(ctx, c.BankURL) })
	wg.Go(func() { ledger = adminState(ctx, c.LedgerURL) })
	wg.Go(func() { bank = adminState(ctx, c.BankURL) })
	wg.Go(func() { consumers, lagErr = c.Lag(ctx) })
	wg.Wait()

	kafka := statusUp
	if lagErr != nil {
		kafka = statusDown
	}
	st := State{At: time.Now().UTC(), Consumers: consumers, Ledger: ledger, Bank: bank,
		Components: []Component{{"ledger-api", ledgerStatus}, {"bank-emulator", bankStatus}, {"kafka", kafka}}}
	for _, g := range groups {
		// A consumer is alive if its group has members. Without Kafka there is no telling.
		status := statusUnknown
		for _, con := range consumers {
			if con.Group == g {
				status = statusDown
				if con.Members > 0 {
					status = statusUp
				}
			}
		}
		st.Components = append(st.Components, Component{g, status})
	}
	return st
}

func readiness(ctx context.Context, url string) string {
	if _, err := fetch(ctx, url+"/readyz"); err != nil {
		return statusDown
	}
	return statusUp
}

// adminState returns nil unless the service answers with JSON, e.g. when its admin API is off.
func adminState(ctx context.Context, url string) json.RawMessage {
	b, err := fetch(ctx, url+"/v1/admin/state")
	if err != nil || !json.Valid(b) {
		return nil
	}
	return b
}

func fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: status %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// kafkaLag reads the groups' progress. It joins no group and commits nothing.
func kafkaLag(adm *kadm.Client) func(context.Context) ([]Consumer, error) {
	return func(ctx context.Context) ([]Consumer, error) {
		lags, err := adm.Lag(ctx, groups...)
		if err != nil {
			return nil, err
		}
		if err := lags.Error(); err != nil {
			return nil, err
		}
		var out []Consumer
		for _, g := range lags.Sorted() {
			c := Consumer{Group: g.Group, Members: len(g.Members), Lag: g.Lag.Total()}
			for _, p := range g.Lag.Sorted() {
				c.Partitions = append(c.Partitions, Partition{p.Topic, p.Partition, p.Commit.At, p.End.Offset, p.Lag})
			}
			out = append(out, c)
		}
		return out, nil
	}
}
