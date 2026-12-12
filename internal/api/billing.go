package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"control-plane/internal/billing"
	"control-plane/internal/metering"
	"control-plane/internal/subscription"
)

// BillingAPI exposes OpenMeter BFF and Kill Bill orchestration endpoints.
type BillingAPI struct {
	svc *billing.Service
}

// NewBillingAPI creates a BillingAPI handler set.
func NewBillingAPI(svc *billing.Service) *BillingAPI {
	return &BillingAPI{svc: svc}
}

// Routes registers all billing and OpenMeter BFF endpoints.
func (a *BillingAPI) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/tenants/{id}/usage", a.getTenantUsage)
	mux.HandleFunc("PUT /api/v1/tenants/{id}/subscriptions/{component}", a.syncSubscription)
	mux.HandleFunc("GET /api/v1/tenants/{id}/invoices", a.listInvoices)
	mux.HandleFunc("POST /api/v1/tenants/{id}/invoices/{invoiceId}/refund", a.refundInvoice)
	mux.HandleFunc("POST /api/v1/billing/webhooks/killbill", a.killBillWebhook)
	mux.HandleFunc("POST /api/v1/billing/rollup", a.runRollup)
}

// RoutesBillingOnly registers only the new invoice/refund/webhook/rollup routes (for memory fallback mode).
func (a *BillingAPI) RoutesBillingOnly(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/tenants/{id}/invoices", a.listInvoices)
	mux.HandleFunc("POST /api/v1/tenants/{id}/invoices/{invoiceId}/refund", a.refundInvoice)
	mux.HandleFunc("POST /api/v1/billing/webhooks/killbill", a.killBillWebhook)
	mux.HandleFunc("POST /api/v1/billing/rollup", a.runRollup)
}

func (a *BillingAPI) getTenantUsage(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	component := strings.TrimSpace(r.URL.Query().Get("component"))
	res, err := a.svc.GetTenantUsage(ctx, r.PathValue("id"), component)
	if err != nil {
		writeBillingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *BillingAPI) syncSubscription(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	var body struct {
		Plan string `json:"plan"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeCodedError(w, http.StatusBadRequest, "invalid_plan", "invalid json")
		return
	}
	res, err := a.svc.SyncSubscription(ctx, r.PathValue("id"), r.PathValue("component"), body.Plan)
	if err != nil {
		writeBillingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *BillingAPI) listInvoices(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	invoices, err := a.svc.ListInvoices(ctx, r.PathValue("id"))
	if err != nil {
		writeBillingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoices": invoices})
}

func (a *BillingAPI) refundInvoice(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	var in billing.RefundInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeCodedError(w, http.StatusBadRequest, "invalid_refund", "invalid json")
		return
	}
	res, err := a.svc.RefundInvoice(ctx, r.PathValue("id"), r.PathValue("invoiceId"), in)
	if err != nil {
		writeBillingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *BillingAPI) killBillWebhook(w http.ResponseWriter, r *http.Request) {
	var payload billing.KillBillWebhookPayload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&payload); err != nil {
		writeCodedError(w, http.StatusBadRequest, "invalid_payload", "invalid json")
		return
	}
	sig := r.Header.Get("X-Killbill-Signature")
	if err := a.svc.HandleWebhook(r.Context(), sig, payload); err != nil {
		if errors.Is(err, billing.ErrInvalidWebhook) {
			writeCodedError(w, http.StatusUnauthorized, "invalid_signature", err.Error())
			return
		}
		writeBillingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"processed": true})
}

func (a *BillingAPI) runRollup(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	res, err := a.svc.RunRollup(ctx, time.Now().UTC())
	if err != nil {
		writeBillingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func writeBillingError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, subscription.ErrUnauthorized):
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", err.Error())
	case errors.Is(err, subscription.ErrForbidden):
		writeCodedError(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, subscription.ErrNotFound):
		writeCodedError(w, http.StatusNotFound, "invoice_not_found", err.Error())
	case errors.Is(err, billing.ErrInvalidInput):
		writeCodedError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, metering.ErrUpstream):
		writeCodedError(w, http.StatusBadGateway, "metering_upstream_error", err.Error())
	case errors.Is(err, billing.ErrKillBillUpstream):
		writeCodedError(w, http.StatusBadGateway, "billing_upstream_error", err.Error())
	default:
		writeCodedError(w, http.StatusInternalServerError, "internal_error", "billing operation failed")
	}
}
