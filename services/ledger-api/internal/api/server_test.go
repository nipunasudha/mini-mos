package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/metrics"
)

// The store is nil: a request that got past routing or validation would panic.
func get(t *testing.T, path string) int {
	t.Helper()
	w := httptest.NewRecorder()
	New(nil, metrics.New(), false).Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w.Code
}

func TestAdminRoutesDoNotExistWhenOff(t *testing.T) {
	for _, path := range []string{"/v1/admin/clients", "/v1/admin/state"} {
		// 405 for clients would mean the POST route is there.
		if code := get(t, path); code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, code)
		}
	}
}

func TestTransactionsLimitIsChecked(t *testing.T) {
	for _, limit := range []string{"0", "-1", "201", "ten"} {
		if code := get(t, "/v1/clients/c-1/transactions?limit="+limit); code != http.StatusBadRequest {
			t.Errorf("limit=%s gives %d, want 400", limit, code)
		}
	}
}
