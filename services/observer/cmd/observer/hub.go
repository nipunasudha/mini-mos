package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	bufferSize      = 500 // newest messages kept for browsers that connect later
	subscriberQueue = 256 // frames a browser may fall behind before it is dropped
)

// Message is one Kafka record as the browser sees it. Exactly one of Value and Text is set.
type Message struct {
	ID        string            `json:"id"`
	Topic     string            `json:"topic"`
	Partition int32             `json:"partition"`
	Offset    int64             `json:"offset"`
	Key       string            `json:"key"` // the client ID on every topic
	Headers   map[string]string `json:"headers,omitempty"`
	Timestamp time.Time         `json:"timestamp"` // when it reached Kafka
	Value     json.RawMessage   `json:"value,omitempty"`
	Text      string            `json:"text,omitempty"` // a value that is not JSON
}

func newMessage(r *kgo.Record) Message {
	m := Message{
		// The timestamp is part of the ID because offsets start again at 0 when the
		// cluster's broker loses its (ephemeral) storage.
		ID:    fmt.Sprintf("%s/%d/%d@%d", r.Topic, r.Partition, r.Offset, r.Timestamp.UnixMilli()),
		Topic: r.Topic, Partition: r.Partition, Offset: r.Offset,
		Key: string(r.Key), Timestamp: r.Timestamp.UTC(),
	}
	if json.Valid(r.Value) {
		m.Value = r.Value
	} else {
		m.Text = string(r.Value)
	}
	for _, h := range r.Headers {
		if m.Headers == nil {
			m.Headers = map[string]string{}
		}
		m.Headers[h.Key] = string(h.Value)
	}
	return m
}

// Scope is what a subscriber may see: everything, or one client. The zero value sees nothing.
type Scope struct {
	All      bool
	ClientID string
}

func (s Scope) sees(m Message) bool { return s.All || (s.ClientID != "" && m.Key == s.ClientID) }

func (s Scope) label() string {
	if s.All {
		return "all"
	}
	return "client"
}

// frame is one server-sent event.
type frame struct {
	event string
	data  []byte
}

type Subscriber struct {
	scope  Scope
	frames chan frame // closed when the subscriber is dropped
}

// Hub keeps the newest messages and passes new ones to every connected browser.
type Hub struct {
	mu       sync.Mutex
	buffer   []Message
	subs     map[*Subscriber]struct{}
	streams  *prometheus.GaugeVec
	messages *prometheus.CounterVec
}

func newHub(reg prometheus.Registerer) *Hub {
	h := &Hub{
		subs: map[*Subscriber]struct{}{},
		streams: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "observer_streams", Help: "Connected browsers, by what they may see.",
		}, []string{"scope"}),
		messages: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "observer_messages_total", Help: "Kafka messages read, by topic.",
		}, []string{"topic"}),
	}
	reg.MustRegister(h.streams, h.messages)
	return h
}

// Subscribe returns the buffered messages and a subscriber for everything after them.
// Both happen under one lock, so no message is missed or sent twice in between.
func (h *Hub) Subscribe(scope Scope) ([]Message, *Subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var replay []Message
	for _, m := range h.buffer {
		if scope.sees(m) {
			replay = append(replay, m)
		}
	}
	s := &Subscriber{scope: scope, frames: make(chan frame, subscriberQueue)}
	h.subs[s] = struct{}{}
	h.streams.WithLabelValues(scope.label()).Inc()
	return replay, s
}

func (h *Hub) Unsubscribe(s *Subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.drop(s)
}

func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

func (h *Hub) Publish(m Message) {
	h.messages.WithLabelValues(m.Topic).Inc()
	data := mustJSON(m)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.buffer = append(h.buffer, m)
	if len(h.buffer) > bufferSize {
		h.buffer = h.buffer[1:]
	}
	for s := range h.subs {
		if s.scope.sees(m) {
			h.send(s, frame{"message", data})
		}
	}
}

func (h *Hub) PublishState(st State) {
	all, client := mustJSON(st), mustJSON(st.forClients())
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if s.scope.All {
			h.send(s, frame{"state", all})
		} else {
			h.send(s, frame{"state", client})
		}
	}
}

// send never waits: a browser that cannot keep up is dropped, and gets the buffer again
// when it reconnects. The caller holds the lock.
func (h *Hub) send(s *Subscriber, f frame) {
	select {
	case s.frames <- f:
	default:
		slog.Warn("dropping a slow stream", "scope", s.scope.label())
		h.drop(s)
	}
}

// drop is safe to call twice: once here, once by the HTTP handler. The caller holds the lock.
func (h *Hub) drop(s *Subscriber) {
	if _, ok := h.subs[s]; !ok {
		return
	}
	delete(h.subs, s)
	close(s.frames)
	h.streams.WithLabelValues(s.scope.label()).Dec()
}

// mustJSON is for our own types, whose raw JSON parts were checked when they arrived.
func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
