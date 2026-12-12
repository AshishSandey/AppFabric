package tenant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

type CreateInput struct {
	ClientID      string        `json:"client_id"`
	Name          string        `json:"name"`
	Slug          string        `json:"slug"`
	IsolationMode IsolationMode `json:"isolation_mode"`
}

type CreateClientInput struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type Provisioner interface {
	ProvisionRealm(ctx context.Context, id, name string) (realmID, issuerURL string, err error)
}

type Option func(*Service)

func WithProvisioner(p Provisioner) Option {
	return func(s *Service) {
		s.provisioner = p
	}
}

type Service struct {
	store       Store
	clientStore ClientStore
	provisioner Provisioner
	onCreated   func(ctx context.Context, t Tenant)
}

func WithClientStore(cs ClientStore) Option {
	return func(s *Service) {
		s.clientStore = cs
	}
}

func WithOnCreated(fn func(ctx context.Context, t Tenant)) Option {
	return func(s *Service) {
		s.onCreated = fn
	}
}

func NewService(store Store, opts ...Option) *Service {
	s := &Service{store: store}
	if cs, ok := store.(ClientStore); ok {
		s.clientStore = cs
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Service) Create(ctx context.Context, in CreateInput) (Tenant, error) {
	t := Tenant{
		ID:            newID(),
		ClientID:      in.ClientID,
		Name:          in.Name,
		Slug:          in.Slug,
		Plan:          PlanFree,
		Status:        StatusPending,
		IsolationMode: in.IsolationMode,
		CreatedAt:     time.Now().UTC(),
	}
	if err := t.Validate(); err != nil {
		return Tenant{}, err
	}
	if t.ClientID != "" {
		if s.clientStore == nil {
			return Tenant{}, fmt.Errorf("%w: client store unavailable", ErrInvalid)
		}
		if _, err := s.clientStore.GetClient(ctx, t.ClientID); err != nil {
			return Tenant{}, fmt.Errorf("%w: unknown client_id", ErrInvalid)
		}
	}

	if s.provisioner != nil {
		realmID, issuerURL, err := s.provisioner.ProvisionRealm(ctx, t.Slug, t.Name)
		if err != nil {
			return Tenant{}, fmt.Errorf("%w: %v", ErrProvisionFailed, err)
		}
		t.RealmID = realmID
		t.IssuerURL = issuerURL
		t.Status = StatusReady
	}

	if err := s.store.Create(ctx, t); err != nil {
		return Tenant{}, err
	}
	if s.onCreated != nil {
		s.onCreated(ctx, t)
	}
	return t, nil
}

func (s *Service) Get(ctx context.Context, id string) (Tenant, error) {
	return s.store.Get(ctx, id)
}

func (s *Service) List(ctx context.Context) ([]Tenant, error) {
	return s.store.List(ctx)
}

func (s *Service) ListByClient(ctx context.Context, clientID string) ([]Tenant, error) {
	all, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	if clientID == "" {
		return all, nil
	}
	out := make([]Tenant, 0, len(all))
	for _, t := range all {
		if t.ClientID == clientID {
			out = append(out, t)
		}
	}
	return out, nil
}

func (s *Service) CreateClient(ctx context.Context, in CreateClientInput) (Client, error) {
	if s.clientStore == nil {
		return Client{}, fmt.Errorf("%w: client store unavailable", ErrInvalid)
	}
	c := Client{
		ID:        "cli_" + newID(),
		Slug:      in.Slug,
		Name:      in.Name,
		CreatedAt: time.Now().UTC(),
	}
	if err := c.Validate(); err != nil {
		return Client{}, err
	}
	if err := s.clientStore.CreateClient(ctx, c); err != nil {
		return Client{}, err
	}
	return c, nil
}

func (s *Service) GetClient(ctx context.Context, id string) (Client, error) {
	if s.clientStore == nil {
		return Client{}, ErrNotFound
	}
	return s.clientStore.GetClient(ctx, id)
}

func (s *Service) ListClients(ctx context.Context) ([]Client, error) {
	if s.clientStore == nil {
		return nil, nil
	}
	return s.clientStore.ListClients(ctx)
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}