package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"control-plane/internal/tenant"
)

type ClientAPI struct {
	svc *tenant.Service
}

func NewClientAPI(svc *tenant.Service) *ClientAPI {
	return &ClientAPI{svc: svc}
}

func (a *ClientAPI) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/clients", a.list)
	mux.HandleFunc("POST /api/v1/clients", a.create)
}

func (a *ClientAPI) create(w http.ResponseWriter, r *http.Request) {
	var in tenant.CreateClientInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	c, err := a.svc.CreateClient(r.Context(), in)
	if err != nil {
		switch {
		case errors.Is(err, tenant.ErrInvalid):
			writeError(w, http.StatusBadRequest, "invalid client")
		case errors.Is(err, tenant.ErrExists):
			writeError(w, http.StatusConflict, "client already exists")
		default:
			writeError(w, http.StatusInternalServerError, "create failed")
		}
		return
	}

	w.Header().Set("Location", "/api/v1/clients/"+c.ID)
	writeJSON(w, http.StatusCreated, c)
}

func (a *ClientAPI) list(w http.ResponseWriter, r *http.Request) {
	clients, err := a.svc.ListClients(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list failed")
		return
	}
	if clients == nil {
		clients = []tenant.Client{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"clients": clients})
}
