package consumer

import "time"

// stuckAfter is how long every Kafka fetch may fail before the service gives up and exits.
// A normal broker restart is over well within it. What it catches is a client that never
// recovers on its own: after the broker loses its (ephemeral) storage, the topics come back
// with new IDs, and a client still holding the old ones fails with UNKNOWN_TOPIC_ID forever.
// Exiting lets Kubernetes restart the container with a fresh client.
const stuckAfter = time.Minute

// stuck measures how long fetches have been failing without a clean poll in between.
type stuck struct{ since time.Time }

// update records one poll and returns how long the failures have lasted (0 after a clean poll).
func (s *stuck) update(failed bool, now time.Time) time.Duration {
	if !failed {
		s.since = time.Time{}
		return 0
	}
	if s.since.IsZero() {
		s.since = now
	}
	return now.Sub(s.since)
}
