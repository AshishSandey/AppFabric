package metering

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cloudevents/sdk-go/v2/event"
	openmeter "github.com/openmeterio/openmeter/api/client/go"
)

var (
	ErrInvalidEvent = errors.New("invalid cloud event")
	ErrUpstream     = errors.New("openmeter upstream error")
)

// Client wraps the OpenMeter Go SDK (self-hosted) and Kong Konnect v3 /v3/openmeter/* API.
type Client struct {
	baseURL    string
	apiKey     string
	isKonnect  bool
	httpClient *http.Client
	sdk        openmeter.ClientWithResponsesInterface
	policies   map[string]MeterSpec
}

// NewClient constructs an OpenMeter client for Kong Konnect Cloud or self-hosted deployments.
func NewClient(cfg Config) (*Client, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("%w: base URL is required", ErrUpstream)
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	httpClient := &http.Client{Timeout: timeout}

	authEditor := openmeter.WithRequestEditorFn(func(ctx context.Context, req *http.Request) error {
		if cfg.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
		}
		return nil
	})
	sdk, err := openmeter.NewClientWithResponses(
		baseURL,
		openmeter.WithHTTPClient(httpClient),
		authEditor,
	)
	if err != nil {
		return nil, fmt.Errorf("create openmeter sdk client: %w", err)
	}

	policies := make(map[string]MeterSpec)
	for _, m := range DefaultMeters() {
		policies[m.MeterSlug] = m
	}

	isKonnect := strings.EqualFold(strings.TrimSpace(cfg.APIVersion), "v3") ||
		strings.Contains(strings.ToLower(baseURL), "konghq.com")

	return &Client{
		baseURL:    baseURL,
		apiKey:     cfg.APIKey,
		isKonnect:  isKonnect,
		httpClient: httpClient,
		sdk:        sdk,
		policies:   policies,
	}, nil
}

func (c *Client) apiPrefix() string {
	if c.isKonnect {
		return "/v3/openmeter"
	}
	return "/api/v1"
}

func (c *Client) doJSON(ctx context.Context, method, fullURL, contentType string, body []byte) (int, []byte, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, r)
	if err != nil {
		return 0, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, raw, err
}

// IngestEvent emits a CloudEvents v1.0 event to OpenMeter with bounded retries.
func (c *Client) IngestEvent(ctx context.Context, evt CloudEvent) error {
	if strings.TrimSpace(evt.ID) == "" ||
		strings.TrimSpace(evt.Source) == "" ||
		strings.TrimSpace(evt.Type) == "" ||
		strings.TrimSpace(evt.Subject) == "" {
		return fmt.Errorf("%w: id, source, type, and subject are required", ErrInvalidEvent)
	}
	ts := evt.Time
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	body := event.New()
	body.SetID(evt.ID)
	body.SetSource(evt.Source)
	body.SetType(evt.Type)
	body.SetSubject(evt.Subject)
	body.SetTime(ts)
	if evt.Data != nil {
		if err := body.SetData(event.ApplicationJSON, evt.Data); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidEvent, err)
		}
	}

	var rawKonnect []byte
	if c.isKonnect {
		var err error
		rawKonnect, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidEvent, err)
		}
	}

	var lastErr error
	backoff := 20 * time.Millisecond
	for attempt := 0; attempt < 3; attempt++ {
		var status int
		var err error
		if c.isKonnect {
			status, _, err = c.doJSON(ctx, http.MethodPost, c.baseURL+"/v3/openmeter/events", "application/cloudevents+json", rawKonnect)
		} else {
			var resp *openmeter.IngestEventsResponse
			resp, err = c.sdk.IngestEventsWithResponse(ctx, body)
			if resp != nil {
				status = resp.StatusCode()
			}
		}

		if err == nil && status >= 200 && status < 300 {
			return nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("status %d", status)
			if status >= 400 && status < 500 && status != http.StatusTooManyRequests {
				return fmt.Errorf("%w: %v", ErrUpstream, lastErr)
			}
		}
		if attempt < 2 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
				backoff *= 2
			}
		}
	}
	return fmt.Errorf("%w: %v", ErrUpstream, lastErr)
}

// CheckEntitlement queries OpenMeter's Entitlements API for a tenant's feature access.
func (c *Client) CheckEntitlement(ctx context.Context, tenantID, featureKey string) (EntitlementCheckResult, error) {
	spec, hasPolicy := c.policies[featureKey]
	enforcement := EnforcementHardBlock
	if hasPolicy {
		enforcement = spec.Enforcement
	}

	endpoint := fmt.Sprintf("%s%s/subjects/%s/entitlements/%s/value",
		c.baseURL, c.apiPrefix(), url.PathEscape(tenantID), url.PathEscape(featureKey))
	status, rawBody, err := c.doJSON(ctx, http.MethodGet, endpoint, "", nil)
	if err != nil || status >= 500 {
		if enforcement == EnforcementSoftWarn {
			log.Printf("metering: soft_warn fail-open for tenant=%s feature=%s: %v", tenantID, featureKey, err)
			return EntitlementCheckResult{
				FeatureKey:  featureKey,
				Allowed:     true,
				Enforcement: enforcement,
			}, nil
		}
		return EntitlementCheckResult{}, fmt.Errorf("%w: entitlement check failed", ErrUpstream)
	}
	if status != http.StatusOK {
		return EntitlementCheckResult{}, fmt.Errorf("%w: status %d: %s", ErrUpstream, status, strings.TrimSpace(string(rawBody)))
	}

	var raw struct {
		HasAccess bool    `json:"hasAccess"`
		Usage     float64 `json:"usage"`
		Balance   float64 `json:"balance"`
		Overage   float64 `json:"overage"`
	}
	if err := json.Unmarshal(rawBody, &raw); err != nil {
		return EntitlementCheckResult{}, fmt.Errorf("decode entitlement response: %w", err)
	}

	limit := raw.Usage + raw.Balance
	if hasPolicy && limit == 0 {
		limit = spec.FreeLimit
	}
	return EntitlementCheckResult{
		FeatureKey:  featureKey,
		Allowed:     raw.HasAccess,
		Enforcement: enforcement,
		Current:     raw.Usage,
		Limit:       limit,
		Remaining:   raw.Balance,
		Overage:     raw.Overage,
	}, nil
}

// QueryMeterUsage queries aggregated meter values for a tenant from OpenMeter.
func (c *Client) QueryMeterUsage(ctx context.Context, tenantID, meterSlug string, from, to time.Time) (MeterUsageValue, error) {
	if c.isKonnect {
		q := url.Values{}
		q.Set("subject", tenantID)
		q.Set("from", from.UTC().Format(time.RFC3339))
		q.Set("to", to.UTC().Format(time.RFC3339))
		endpoint := fmt.Sprintf("%s/v3/openmeter/meters/%s/values?%s",
			c.baseURL, url.PathEscape(meterSlug), q.Encode())
		status, rawBody, err := c.doJSON(ctx, http.MethodGet, endpoint, "", nil)
		if err != nil {
			return MeterUsageValue{}, fmt.Errorf("%w: %v", ErrUpstream, err)
		}
		if status != http.StatusOK {
			return MeterUsageValue{}, fmt.Errorf("%w: status %d: %s", ErrUpstream, status, strings.TrimSpace(string(rawBody)))
		}
		var out struct {
			Data []struct {
				Value float64 `json:"value"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rawBody, &out); err != nil {
			return MeterUsageValue{}, fmt.Errorf("decode meter values: %w", err)
		}
		var total float64
		for _, row := range out.Data {
			total += row.Value
		}
		return MeterUsageValue{
			MeterSlug:   meterSlug,
			Subject:     tenantID,
			Value:       total,
			WindowStart: from,
			WindowEnd:   to,
		}, nil
	}

	params := &openmeter.GetValuesByMeterIdParams{
		Subject: &tenantID,
		From:    &from,
		To:      &to,
	}
	resp, err := c.sdk.GetValuesByMeterIdWithResponse(ctx, meterSlug, params)
	if err != nil {
		return MeterUsageValue{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return MeterUsageValue{}, fmt.Errorf("%w: status %d", ErrUpstream, resp.StatusCode())
	}

	var total float64
	for _, row := range resp.JSON200.Data {
		total += row.Value
	}
	return MeterUsageValue{
		MeterSlug:   meterSlug,
		Subject:     tenantID,
		Value:       total,
		WindowStart: from,
		WindowEnd:   to,
	}, nil
}

// SyncEntitlement creates or replaces a tenant's metered entitlement in OpenMeter.
func (c *Client) SyncEntitlement(ctx context.Context, tenantID, featureKey string, limit float64) error {
	endpoint := fmt.Sprintf("%s%s/subjects/%s/entitlements",
		c.baseURL, c.apiPrefix(), url.PathEscape(tenantID))
	payload := map[string]any{
		"type":            "metered",
		"featureKey":      featureKey,
		"isSoftLimit":     false,
		"issueAfterReset": limit,
		"usagePeriod": map[string]any{
			"interval": "MONTH",
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	status, rawBody, err := c.doJSON(ctx, http.MethodPost, endpoint, "application/json", raw)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("%w: sync entitlement status %d: %s", ErrUpstream, status, strings.TrimSpace(string(rawBody)))
	}
	return nil
}
