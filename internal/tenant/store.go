package tenant

import (
	"context"
	"sort"
	"sync"
)

type Store interface {
	Create(ctx context.Context, t Tenant) error
	Get(ctx context.Context, id string) (Tenant, error)
	GetBySlug(ctx context.Context, slug string) (Tenant, error)
	List(ctx context.Context) ([]Tenant, error)
}

type ClientStore interface {
	CreateClient(ctx context.Context, c Client) error
	GetClient(ctx context.Context, id string) (Client, error)
	ListClients(ctx context.Context) ([]Client, error)
}

type MemoryStore struct {
	mu            sync.RWMutex
	byID          map[string]Tenant
	bySlug        map[string]string
	clientsByID   map[string]Client
	clientsBySlug map[string]string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		byID:          make(map[string]Tenant),
		bySlug:        make(map[string]string),
		clientsByID:   make(map[string]Client),
		clientsBySlug: make(map[string]string),
	}
}

func (s *MemoryStore) Create(_ context.Context, t Tenant) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.bySlug[t.Slug]; ok {
		return ErrExists
	}
	s.byID[t.ID] = t
	s.bySlug[t.Slug] = t.ID
	return nil
}

func (s *MemoryStore) Get(_ context.Context, id string) (Tenant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	t, ok := s.byID[id]
	if !ok {
		return Tenant{}, ErrNotFound
	}
	return t, nil
}

func (s *MemoryStore) GetBySlug(_ context.Context, slug string) (Tenant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	id, ok := s.bySlug[slug]
	if !ok {
		return Tenant{}, ErrNotFound
	}
	return s.byID[id], nil
}

func (s *MemoryStore) List(_ context.Context) ([]Tenant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Tenant, 0, len(s.byID))
	for _, t := range s.byID {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (s *MemoryStore) CreateClient(_ context.Context, c Client) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.clientsBySlug[c.Slug]; ok {
		return ErrExists
	}
	s.clientsByID[c.ID] = c
	s.clientsBySlug[c.Slug] = c.ID
	return nil
}

func (s *MemoryStore) GetClient(_ context.Context, id string) (Client, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	c, ok := s.clientsByID[id]
	if !ok {
		return Client{}, ErrNotFound
	}
	return c, nil
}

func (s *MemoryStore) ListClients(_ context.Context) ([]Client, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Client, 0, len(s.clientsByID))
	for _, c := range s.clientsByID {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}