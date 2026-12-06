package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestHandle(t *testing.T) {
	var buf bytes.Buffer
	n := newNotifier(slog.New(slog.NewTextHandler(&buf, nil)), prometheus.NewRegistry())

	n.handle([]byte(`{"event_id":"e1","type":"pots.shortfall","client_id":"c-1001","data":` +
		`{"bill_id":"b1","pot":"rent","payee":"Landlord","due_date":"2026-12-10","needed_cents":120000,"available_cents":45000}}`))
	n.handle([]byte(`not json`))

	for _, want := range []string{
		`level=WARN msg="pot shortfall" client_id=c-1001 pot=rent payee=Landlord due_date=2026-12-10 short_by_cents=75000`,
		`level=ERROR msg="bad shortfall event"`,
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("log missing %q in:\n%s", want, buf.String())
		}
	}
	if got := testutil.ToFloat64(n.shortfalls.WithLabelValues("rent")); got != 1 {
		t.Errorf("shortfalls{pot=rent} = %v, want 1", got)
	}
	if got := testutil.ToFloat64(n.badEvents); got != 1 {
		t.Errorf("bad events = %v, want 1", got)
	}
}
