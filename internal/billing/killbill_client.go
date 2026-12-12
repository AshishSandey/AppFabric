package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

var ErrKillBillUpstream = errors.New("killbill upstream error")

// KillBillConfig configures the Kill Bill REST client.
type KillBillConfig struct {
	BaseURL   string
	Username  string
	Password  string
	APIKey    string
	APISecret string
	Timeout   time.Duration
}

// KillBillInvoice represents a Kill Bill invoice summary.
type KillBillInvoice struct {
	InvoiceID   string  `json:"invoiceId"`
	AccountID   string  `json:"accountId"`
	Amount      float64 `json:"amount"`
	Balance     float64 `json:"balance"`
	Currency    string  `json:"currency"`
	Status      string  `json:"status"`
	InvoiceDate string  `json:"invoiceDate"`
}

// RefundInput defines an itemized/amount refund request against a Kill Bill payment.
type RefundInput struct {
	PaymentID  string  `json:"payment_id"`
	Amount     float64 `json:"amount"`
	Currency   string  `json:"currency"`
	Reason     string  `json:"reason"`
	IsAdjusted bool    `json:"is_adjusted"`
}

// RefundResult holds the Kill Bill refund outcome.
type RefundResult struct {
	RefundID  string  `json:"refund_id"`
	InvoiceID string  `json:"invoice_id"`
	Status    string  `json:"status"`
	Amount    float64 `json:"amount"`
	Currency  string  `json:"currency"`
}

// UsageRecord represents a Kill Bill usage record pushed during rollup.
type UsageRecord struct {
	SubscriptionID string
	UnitType       string
	TrackingID     string
	RecordDate     string
	Amount         int64
}

// KillBillClient talks to Kill Bill's /1.0/kb REST API.
type KillBillClient struct {
	cfg        KillBillConfig
	baseURL    string
	httpClient *http.Client
}

// NewKillBillClient creates a Kill Bill REST client.
func NewKillBillClient(cfg KillBillConfig) (*KillBillClient, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("%w: base URL is required", ErrKillBillUpstream)
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &KillBillClient{
		cfg:        cfg,
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: timeout},
	}, nil
}

func (c *KillBillClient) newRequest(ctx context.Context, method, relPath string, body any) (*http.Request, error) {
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+relPath, r)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if c.cfg.Username != "" {
		req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	}
	if c.cfg.APIKey != "" {
		req.Header.Set("X-Killbill-ApiKey", c.cfg.APIKey)
		req.Header.Set("X-Killbill-ApiSecret", c.cfg.APISecret)
	}
	req.Header.Set("X-Killbill-CreatedBy", "appfabric-control-plane")
	return req, nil
}

// CreateAccount creates a Kill Bill account for an AppFabric tenant and returns its accountId.
func (c *KillBillClient) CreateAccount(ctx context.Context, tenantID, name, email string) (string, error) {
	payload := map[string]any{
		"externalKey": tenantID,
		"name":        name,
		"email":       email,
		"currency":    "USD",
	}
	req, err := c.newRequest(ctx, http.MethodPost, "/1.0/kb/accounts", payload)
	if err != nil {
		return "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrKillBillUpstream, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusOK {
		if loc := resp.Header.Get("Location"); loc != "" {
			return path.Base(loc), nil
		}
		var out struct {
			AccountID string `json:"accountId"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err == nil && out.AccountID != "" {
			return out.AccountID, nil
		}
		return "kb-acct-" + tenantID, nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return "", fmt.Errorf("%w: create account status %d: %s", ErrKillBillUpstream, resp.StatusCode, strings.TrimSpace(string(b)))
}

// UpsertSubscription creates a subscription for a Kill Bill account and returns its subscriptionId.
func (c *KillBillClient) UpsertSubscription(ctx context.Context, kbAccountID, planName string) (string, error) {
	payload := map[string]any{
		"accountId": kbAccountID,
		"planName":  planName,
	}
	req, err := c.newRequest(ctx, http.MethodPost, "/1.0/kb/subscriptions", payload)
	if err != nil {
		return "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrKillBillUpstream, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusOK {
		if loc := resp.Header.Get("Location"); loc != "" {
			return path.Base(loc), nil
		}
		var out struct {
			SubscriptionID string `json:"subscriptionId"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err == nil && out.SubscriptionID != "" {
			return out.SubscriptionID, nil
		}
		return "kb-sub-" + kbAccountID, nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return "", fmt.Errorf("%w: upsert subscription status %d: %s", ErrKillBillUpstream, resp.StatusCode, strings.TrimSpace(string(b)))
}

// PushUsage records idempotent usage in Kill Bill via POST /1.0/kb/usages.
func (c *KillBillClient) PushUsage(ctx context.Context, rec UsageRecord) error {
	payload := map[string]any{
		"subscriptionId": rec.SubscriptionID,
		"trackingId":     rec.TrackingID,
		"unitUsageRecords": []map[string]any{
			{
				"unitType": rec.UnitType,
				"usageRecords": []map[string]any{
					{
						"recordDate": rec.RecordDate,
						"amount":     rec.Amount,
					},
				},
			},
		},
	}
	req, err := c.newRequest(ctx, http.MethodPost, "/1.0/kb/usages", payload)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrKillBillUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("%w: push usage status %d: %s", ErrKillBillUpstream, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

// ListInvoices returns invoices for a Kill Bill account.
func (c *KillBillClient) ListInvoices(ctx context.Context, kbAccountID string) ([]KillBillInvoice, error) {
	rel := fmt.Sprintf("/1.0/kb/accounts/%s/invoices", url.PathEscape(kbAccountID))
	req, err := c.newRequest(ctx, http.MethodGet, rel, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrKillBillUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("%w: list invoices status %d: %s", ErrKillBillUpstream, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var invoices []KillBillInvoice
	if err := json.NewDecoder(resp.Body).Decode(&invoices); err != nil {
		return nil, fmt.Errorf("decode invoices: %w", err)
	}
	return invoices, nil
}

// IssueRefund triggers a payment refund in Kill Bill via POST /1.0/kb/payments/{paymentId}/refunds.
func (c *KillBillClient) IssueRefund(ctx context.Context, invoiceID string, in RefundInput) (RefundResult, error) {
	rel := fmt.Sprintf("/1.0/kb/payments/%s/refunds", url.PathEscape(in.PaymentID))
	payload := map[string]any{
		"amount":     in.Amount,
		"currency":   in.Currency,
		"isAdjusted": in.IsAdjusted,
	}
	req, err := c.newRequest(ctx, http.MethodPost, rel, payload)
	if err != nil {
		return RefundResult{}, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return RefundResult{}, fmt.Errorf("%w: %v", ErrKillBillUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return RefundResult{}, fmt.Errorf("%w: refund status %d: %s", ErrKillBillUpstream, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	refundID := "kb-ref-" + in.PaymentID
	if loc := resp.Header.Get("Location"); loc != "" {
		refundID = path.Base(loc)
	}
	return RefundResult{
		RefundID:  refundID,
		InvoiceID: invoiceID,
		Status:    "PROCESSED",
		Amount:    in.Amount,
		Currency:  in.Currency,
	}, nil
}
