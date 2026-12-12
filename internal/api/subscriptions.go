package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"control-plane/internal/subscription"
)

type SubscriptionAPI struct {
	svc *subscription.Service
}

func NewSubscriptionAPI(svc *subscription.Service) *SubscriptionAPI {
	return &SubscriptionAPI{svc: svc}
}

func (a *SubscriptionAPI) Routes(mux *http.ServeMux) {
	a.RoutesCatalogOnly(mux)
	mux.HandleFunc("PUT /api/v1/tenants/{id}/subscriptions/{component}", a.upsertSubscription)
	mux.HandleFunc("GET /api/v1/tenants/{id}/usage", a.getTenantUsage)
}

// RoutesCatalogOnly registers catalog, legacy record/check, and cancel routes without overlapping BillingAPI.
func (a *SubscriptionAPI) RoutesCatalogOnly(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/components", a.listComponents)
	mux.HandleFunc("GET /api/v1/components/{component}/usage", a.getComponentUsage)
	mux.HandleFunc("PUT /api/v1/limits/plans/{component}/{plan}", a.updatePlanLimits)
	mux.HandleFunc("GET /api/v1/tenants/{id}/subscriptions", a.listSubscriptions)
	mux.HandleFunc("DELETE /api/v1/tenants/{id}/subscriptions/{component}", a.cancelSubscription)
	mux.HandleFunc("POST /api/v1/tenants/{id}/usage", a.recordUsage)
	mux.HandleFunc("POST /api/v1/tenants/{id}/usage/check", a.checkUsage)
}

func withActorScope(r *http.Request) (context.Context, bool) {
	role := subscription.ActorRole(strings.TrimSpace(r.Header.Get("X-Actor-Role")))
	if !subscription.IsValidRole(role) {
		return nil, false
	}
	tenantID := strings.TrimSpace(r.Header.Get("X-Tenant-ID"))
	return subscription.WithScope(r.Context(), subscription.Scope{
		Role:     role,
		TenantID: tenantID,
	}), true
}

func (a *SubscriptionAPI) listComponents(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	comps, err := a.svc.ListComponents(ctx)
	if err != nil {
		writeSubError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"components": comps})
}

func (a *SubscriptionAPI) getComponentUsage(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	res, err := a.svc.GetComponentUsage(ctx, r.PathValue("component"), period)
	if err != nil {
		writeSubError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *SubscriptionAPI) updatePlanLimits(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	var in subscription.UpdatePlanLimitsInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeCodedError(w, http.StatusBadRequest, "invalid_input", "invalid json")
		return
	}
	metrics, err := a.svc.UpdatePlanLimits(ctx, r.PathValue("component"), r.PathValue("plan"), in)
	if err != nil {
		writeSubError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"component": r.PathValue("component"),
		"plan":      r.PathValue("plan"),
		"metrics":   metrics,
	})
}

func (a *SubscriptionAPI) listSubscriptions(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	tenantID := r.PathValue("id")
	subs, err := a.svc.ListSubscriptions(ctx, tenantID)
	if err != nil {
		writeSubError(w, err)
		return
	}
	if subs == nil {
		subs = []subscription.Subscription{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":     tenantID,
		"subscriptions": subs,
	})
}

func (a *SubscriptionAPI) upsertSubscription(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	var in subscription.UpsertSubscriptionInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeCodedError(w, http.StatusBadRequest, "invalid_input", "invalid json")
		return
	}
	sub, created, err := a.svc.UpsertSubscription(ctx, r.PathValue("id"), r.PathValue("component"), in)
	if err != nil {
		writeSubError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, sub)
}

func (a *SubscriptionAPI) cancelSubscription(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	sub, err := a.svc.CancelSubscription(ctx, r.PathValue("id"), r.PathValue("component"))
	if err != nil {
		writeSubError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

func (a *SubscriptionAPI) recordUsage(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	var in subscription.RecordUsageInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeCodedError(w, http.StatusBadRequest, "invalid_input", "invalid json")
		return
	}
	res, err := a.svc.RecordUsage(ctx, r.PathValue("id"), in)
	if err != nil {
		writeSubError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *SubscriptionAPI) getTenantUsage(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	compFilter := strings.TrimSpace(r.URL.Query().Get("component"))
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	res, err := a.svc.GetTenantUsage(ctx, r.PathValue("id"), compFilter, period)
	if err != nil {
		writeSubError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *SubscriptionAPI) checkUsage(w http.ResponseWriter, r *http.Request) {
	ctx, ok := withActorScope(r)
	if !ok {
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-Actor-Role")
		return
	}
	var in subscription.UsageCheckInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeCodedError(w, http.StatusBadRequest, "invalid_input", "invalid json")
		return
	}
	res, err := a.svc.CheckUsage(ctx, r.PathValue("id"), in)
	if err != nil {
		writeSubError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func writeCodedError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{
		"code":  code,
		"error": msg,
	})
}

func writeSubError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, subscription.ErrUnauthorized):
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid actor role")
	case errors.Is(err, subscription.ErrForbidden):
		writeCodedError(w, http.StatusForbidden, "forbidden", "insufficient permissions or tenant scope mismatch")
	case errors.Is(err, subscription.ErrNotFound):
		writeCodedError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, subscription.ErrInvalidInput):
		writeCodedError(w, http.StatusBadRequest, "invalid_input", "invalid request payload")
	case errors.Is(err, subscription.ErrConflict):
		writeCodedError(w, http.StatusConflict, "idempotency_conflict", "idempotency key reused with different payload")
	default:
		writeCodedError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}
