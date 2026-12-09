package consumer

import (
	"testing"
	"time"
)

func TestStuck(t *testing.T) {
	var s stuck
	t0 := time.Now()
	steps := []struct {
		failed bool
		at     time.Duration
		want   time.Duration
	}{
		{true, 0, 0}, // first failure starts the clock
		{true, 30 * time.Second, 30 * time.Second},
		{false, 40 * time.Second, 0}, // one clean poll resets it
		{true, 50 * time.Second, 0},  // so the clock starts again here
		{true, 2 * time.Minute, 70 * time.Second},
	}
	for _, st := range steps {
		if got := s.update(st.failed, t0.Add(st.at)); got != st.want {
			t.Fatalf("at %s (failed=%v): got %s, want %s", st.at, st.failed, got, st.want)
		}
	}
}
