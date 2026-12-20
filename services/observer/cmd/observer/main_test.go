package main

import (
	"fmt"
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"
)

// After a pause the cluster's Kafka comes up minutes after us. We must answer health checks
// in the meantime, or Kubernetes kills us over and over.
func TestAnswersHealthChecksWhileKafkaIsDown(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	t.Setenv("PORT", fmt.Sprint(port))
	t.Setenv("KAFKA_BROKERS", "127.0.0.1:1") // nothing listens here
	t.Setenv("LEDGER_URL", "http://127.0.0.1:1")
	t.Setenv("BANK_URL", "http://127.0.0.1:1")

	stopped := make(chan error, 1)
	go func() { stopped <- run() }()

	status := func(path string) int {
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d%s", port, path))
		if err != nil {
			return 0
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	deadline := time.Now().Add(5 * time.Second)
	for status("/healthz") != http.StatusOK {
		if time.Now().After(deadline) {
			t.Fatal("/healthz does not answer while Kafka is down")
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, path := range []string{"/readyz", "/v1/stream/all"} {
		if got := status(path); got != http.StatusServiceUnavailable {
			t.Errorf("%s = %d, want 503", path, got)
		}
	}

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-stopped:
		if err != nil {
			t.Errorf("stopping while Kafka is down: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("did not stop while Kafka is down")
	}
}
