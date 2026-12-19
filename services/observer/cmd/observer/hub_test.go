package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"
)

func rec(offset int64, key, value string) Message {
	return newMessage(&kgo.Record{Topic: "payments", Partition: 1, Offset: offset, Key: []byte(key),
		Value: []byte(value), Timestamp: time.UnixMilli(1000 + offset)})
}

func testHub() *Hub { return newHub(prometheus.NewRegistry()) }

func ids(ms []Message) string {
	var out []string
	for _, m := range ms {
		out = append(out, fmt.Sprint(m.Offset))
	}
	return strings.Join(out, ",")
}

func TestMessageKeepsValuesThatAreNotJSON(t *testing.T) {
	good, bad := rec(1, "c-1", `{"a":1}`), rec(2, "c-1", "not json\n")
	if string(good.Value) != `{"a":1}` || good.Text != "" {
		t.Errorf("good = %+v", good)
	}
	if bad.Value != nil || bad.Text != "not json\n" {
		t.Errorf("bad = %+v", bad)
	}
	// Both must survive being sent: one bad record cannot break the stream.
	for _, m := range []Message{good, bad} {
		if b, err := json.Marshal(m); err != nil || strings.Contains(string(b), "\n") {
			t.Errorf("marshal: %s %v", b, err)
		}
	}
}

func TestMessageIDChangesWhenATopicIsRecreated(t *testing.T) {
	a := rec(1, "c-1", `{}`)
	b := a
	if a.ID != b.ID {
		t.Fatal("same record, different ID")
	}
	again := newMessage(&kgo.Record{Topic: "payments", Partition: 1, Offset: 1, Timestamp: time.UnixMilli(9999)})
	if again.ID == a.ID {
		t.Error("the broker lost its storage and reused the offset, but the ID is the same")
	}
}

func TestHubKeepsTheNewestMessages(t *testing.T) {
	h := testHub()
	for i := range int64(bufferSize + 3) {
		h.Publish(rec(i, "c-1", `{}`))
	}
	replay, _ := h.Subscribe(Scope{All: true})
	if len(replay) != bufferSize || replay[0].Offset != 3 || replay[bufferSize-1].Offset != bufferSize+2 {
		t.Errorf("kept %d, first %d", len(replay), replay[0].Offset)
	}
}

func TestClientSeesOnlyItsOwnMessages(t *testing.T) {
	h := testHub()
	publish := func(from int64) {
		h.Publish(rec(from, "c-1", `{}`))
		h.Publish(rec(from+1, "c-2", `{}`))
		h.Publish(rec(from+2, "", `{}`)) // no owner: admin only
		h.Publish(rec(from+3, "c-11", `{}`))
	}
	publish(0)
	replay, one := h.Subscribe(Scope{ClientID: "c-1"})
	adminReplay, admin := h.Subscribe(Scope{All: true})
	_, nobody := h.Subscribe(Scope{}) // a missing client ID must not match a missing key
	if ids(replay) != "0" || ids(adminReplay) != "0,1,2,3" {
		t.Errorf("replay: client %q, admin %q", ids(replay), ids(adminReplay))
	}
	publish(10)
	if len(one.frames) != 1 || len(admin.frames) != 4 || len(nobody.frames) != 0 {
		t.Errorf("live: client %d, admin %d, nobody %d", len(one.frames), len(admin.frames), len(nobody.frames))
	}
	if f := <-one.frames; f.event != "message" || !strings.Contains(string(f.data), `"key":"c-1"`) {
		t.Errorf("frame = %s %s", f.event, f.data)
	}
}

func TestSlowSubscriberIsDroppedWithoutBlockingOthers(t *testing.T) {
	h := testHub()
	_, slow := h.Subscribe(Scope{All: true})
	for i := range int64(subscriberQueue + 1) {
		h.Publish(rec(i, "c-1", `{}`)) // would hang here if the hub waited
	}
	if h.Subscribers() != 0 {
		t.Fatal("the slow subscriber is still there")
	}
	n := 0
	for range slow.frames { // closed, so this ends
		n++
	}
	if n != subscriberQueue {
		t.Errorf("drained %d", n)
	}
	h.Unsubscribe(slow) // the handler's cleanup runs afterwards; it must not panic
	h.Publish(rec(1, "c-1", `{}`))
}

func TestStateForClientsHasOnlyAllowedFields(t *testing.T) {
	h := testHub()
	_, client := h.Subscribe(Scope{ClientID: "c-1"})
	_, admin := h.Subscribe(Scope{All: true})
	h.PublishState(State{
		Components: []Component{{"kafka", statusUp}},
		Consumers:  []Consumer{{Group: "notifier"}},
		Ledger:     json.RawMessage(`{"outbox":{"unpublished":2},"clearing_cents":4500}`),
		Bank:       json.RawMessage(`{"payments":[{"reference":"c-2"}]}`),
	})

	var got map[string]json.RawMessage
	if err := json.Unmarshal((<-client.frames).data, &got); err != nil {
		t.Fatal(err)
	}
	if string(got["outbox_unpublished"]) != "2" {
		t.Errorf("outbox_unpublished = %s", got["outbox_unpublished"])
	}
	for field := range got {
		switch field {
		case "at", "components", "consumers", "outbox_unpublished":
		default:
			t.Errorf("clients can see %q", field)
		}
	}
	if s := string((<-admin.frames).data); !strings.Contains(s, "4500") || !strings.Contains(s, "c-2") {
		t.Errorf("admin state = %s", s)
	}
}
