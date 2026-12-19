// Package bank sends pending payments to the bank. The answer comes back later,
// through the webhook in internal/api.
package bank

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/nipunasudha/mini-mos/services/ledger-api/internal/store"
)

// errRefused means the bank answered and said no (4xx). Anything else that goes wrong
// means the bank is unavailable, and other payments would fail the same way.
var errRefused = errors.New("bank refused the payment")

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{baseURL: baseURL, http: &http.Client{Timeout: 5 * time.Second}}
}

// Pay asks the bank to pay. The payment ID is the idempotency key, so calling it again
// for the same payment is safe.
func (c *Client) Pay(ctx context.Context, p store.OutgoingPayment) error {
	body, err := json.Marshal(map[string]any{
		"payment_id": p.ID, "reference": p.ClientID, "payee": p.Payee, "amount_cents": p.AmountCents})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/payments", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 300 {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return fmt.Errorf("%w: %d: %s", errRefused, resp.StatusCode, msg)
	}
	return fmt.Errorf("bank returned %d: %s", resp.StatusCode, msg)
}
