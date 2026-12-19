package main

import (
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
)

func TestCatchup(t *testing.T) {
	c := newCatchup(map[partition]int64{{"a", 0}: 2, {"b", 0}: 5})
	if c.done() {
		t.Fatal("done before reading anything")
	}
	see := func(topic string, offset int64) { c.saw(&kgo.Record{Topic: topic, Offset: offset}) }
	see("a", 1) // the last record below the end
	see("b", 3)
	see("other", 100)
	if c.done() {
		t.Fatal("b is not finished")
	}
	see("b", 4)
	if !c.done() {
		t.Error("everything was read")
	}
	if !newCatchup(nil).done() {
		t.Error("empty topics need no reading")
	}
}
