package tenant

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

type Status string

const (
	StatusPending      Status = "pending"
	StatusProvisioning Status = "provisioning"
	StatusReady        Status = "ready"
	StatusFailed       Status = "failed"
)

type Plan string

const (
	PlanFree Plan = "free"
)

var (
	ErrInvalid  = errors.New("invalid tenant")
	ErrNotFound = errors.New("tenant not found")
	ErrExists   = errors.New("tenant already exists")
)

var slugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,38}[a-z0-9])$`)

type Tenant struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	Plan      Plan      `json:"plan"`
	Status    Status    `json:"status"`
	RealmID   string    `json:"realm_id,omitempty"`
	IssuerURL string    `json:"issuer_url,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

func (t *Tenant) Validate() error {
	t.Name = strings.TrimSpace(t.Name)
	t.Slug = strings.ToLower(strings.TrimSpace(t.Slug))

	if len(t.Name) < 2 || len(t.Name) > 100 {
		return ErrInvalid
	}
	if !slugPattern.MatchString(t.Slug) {
		return ErrInvalid
	}
	if t.Plan == "" {
		t.Plan = PlanFree
	}
	if t.Status == "" {
		t.Status = StatusPending
	}
	return nil
}