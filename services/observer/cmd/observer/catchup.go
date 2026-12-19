package main

import (
	"context"
	"sync/atomic"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

type partition struct {
	topic string
	id    int32
}

// catchup tells when everything that was on the topics at startup has been read.
type catchup struct {
	remaining map[partition]int64 // end offset of each partition still being read
	finished  atomic.Bool
}

func newCatchup(ends map[partition]int64) *catchup {
	c := &catchup{remaining: ends}
	c.finished.Store(len(ends) == 0)
	return c
}

func (c *catchup) saw(r *kgo.Record) {
	p := partition{r.Topic, r.Partition}
	if end, ok := c.remaining[p]; ok && r.Offset >= end-1 {
		delete(c.remaining, p)
		c.finished.Store(len(c.remaining) == 0)
	}
}

func (c *catchup) done() bool { return c.finished.Load() }

// unread lists the partitions that hold messages now, with their end offsets.
func unread(ctx context.Context, adm *kadm.Client) (map[partition]int64, error) {
	starts, err := adm.ListStartOffsets(ctx, topics...)
	if err == nil {
		err = starts.Error()
	}
	if err != nil {
		return nil, err
	}
	ends, err := adm.ListEndOffsets(ctx, topics...)
	if err == nil {
		err = ends.Error()
	}
	if err != nil {
		return nil, err
	}
	out := map[partition]int64{}
	ends.Each(func(e kadm.ListedOffset) {
		if s, ok := starts.Lookup(e.Topic, e.Partition); ok && e.Offset > s.Offset {
			out[partition{e.Topic, e.Partition}] = e.Offset
		}
	})
	return out, nil
}
