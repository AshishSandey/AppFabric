package tenant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"
)

type CreateInput struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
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
	provisioner Provisioner
	onCreated   func(ctx context.Context, t Tenant)
}

func WithOnCreated(fn func(ctx context.Context, t Tenant)) Option {
	return func(s *Service) {
		s.onCreated = fn
	}
}

func NewService(store Store, opts ...Option) *Service {
	s := &Service{store: store}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Service) Create(ctx context.Context, in CreateInput) (Tenant, error) {
	t := Tenant{
		ID:        newID(),
		Name:      in.Name,
		Slug:      in.Slug,
		Plan:      PlanFree,
		Status:    StatusPending,
		CreatedAt: time.Now().UTC(),
	}
	if err := t.Validate(); err != nil {
		return Tenant{}, err
	}

	if s.provisioner != nil {
		realmID, issuerURL, err := s.provisioner.ProvisionRealm(ctx, t.Slug, t.Name)
		if err != nil {
			return Tenant{}, err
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

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}