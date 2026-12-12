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

type IsolationMode string

const (
	IsolationSharedPool IsolationMode = "shared_pool"
	IsolationDedicated  IsolationMode = "dedicated"
	IsolationSelfHosted IsolationMode = "self_hosted"
)

var (
	ErrInvalid         = errors.New("invalid tenant")
	ErrNotFound        = errors.New("tenant not found")
	ErrExists          = errors.New("tenant already exists")
	ErrProvisionFailed = errors.New("iam provision failed")
)

var slugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,38}[a-z0-9])$`)

type Client struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

func (c *Client) Validate() error {
	c.Name = strings.TrimSpace(c.Name)
	c.Slug = strings.ToLower(strings.TrimSpace(c.Slug))

	if len(c.Name) < 2 || len(c.Name) > 100 {
		return ErrInvalid
	}
	if !slugPattern.MatchString(c.Slug) {
		return ErrInvalid
	}
	return nil
}

type Tenant struct {
	ID            string        `json:"id"`
	ClientID      string        `json:"client_id,omitempty"`
	Slug          string        `json:"slug"`
	Name          string        `json:"name"`
	Plan          Plan          `json:"plan"`
	Status        Status        `json:"status"`
	IsolationMode IsolationMode `json:"isolation_mode"`
	RealmID       string        `json:"realm_id,omitempty"`
	IssuerURL     string        `json:"issuer_url,omitempty"`
	CreatedAt     time.Time     `json:"created_at"`
}

func (t *Tenant) Validate() error {
	t.Name = strings.TrimSpace(t.Name)
	t.Slug = strings.ToLower(strings.TrimSpace(t.Slug))
	t.ClientID = strings.TrimSpace(t.ClientID)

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
	if t.IsolationMode == "" {
		t.IsolationMode = IsolationSharedPool
	}
	switch t.IsolationMode {
	case IsolationSharedPool, IsolationDedicated, IsolationSelfHosted:
	default:
		return ErrInvalid
	}
	return nil
}