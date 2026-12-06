package tenant

import (
	"context"
	"testing"
)

func newTestService() *Service {
	return NewService(NewMemoryStore())
}

func TestCreateValid(t *testing.T) {
	svc := newTestService()

	got, err := svc.Create(context.Background(), CreateInput{Name: "Acme", Slug: "acme"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID == "" {
		t.Fatal("expected id")
	}
	if got.Status != StatusPending {
		t.Fatalf("status = %q, want %q", got.Status, StatusPending)
	}
	if got.Plan != PlanFree {
		t.Fatalf("plan = %q, want %q", got.Plan, PlanFree)
	}
}

func TestCreateDuplicateSlug(t *testing.T) {
	svc := newTestService()
	in := CreateInput{Name: "Acme", Slug: "acme"}

	if _, err := svc.Create(context.Background(), in); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if _, err := svc.Create(context.Background(), in); err != ErrExists {
		t.Fatalf("second create err = %v, want %v", err, ErrExists)
	}
}

func TestCreateInvalid(t *testing.T) {
	cases := []CreateInput{
		{Name: "", Slug: "acme"},
		{Name: "Acme", Slug: "A"},
		{Name: "Acme", Slug: "Acme Corp"},
		{Name: "Acme", Slug: "-acme-"},
	}
	for _, in := range cases {
		if _, err := newTestService().Create(context.Background(), in); err != ErrInvalid {
			t.Fatalf("input %+v err = %v, want %v", in, err, ErrInvalid)
		}
	}
}

func TestGetMissing(t *testing.T) {
	if _, err := newTestService().Get(context.Background(), "nope"); err != ErrNotFound {
		t.Fatalf("err = %v, want %v", err, ErrNotFound)
	}
}

func TestSlugNormalized(t *testing.T) {
	got, err := newTestService().Create(context.Background(), CreateInput{Name: "  Acme  ", Slug: "ACME"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.Name != "Acme" || got.Slug != "acme" {
		t.Fatalf("got name=%q slug=%q", got.Name, got.Slug)
	}
}

type mockProvisioner struct {
	called bool
}

func (m *mockProvisioner) ProvisionRealm(ctx context.Context, id, name string) (string, string, error) {
	m.called = true
	return "realm-" + id, "http://localhost:8081/realms/realm-" + id, nil
}

func TestCreateWithProvisioner(t *testing.T) {
	mock := &mockProvisioner{}
	svc := NewService(NewMemoryStore(), WithProvisioner(mock))

	got, err := svc.Create(context.Background(), CreateInput{Name: "Acme", Slug: "acme-prov"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !mock.called {
		t.Fatal("expected provisioner to be called")
	}
	if got.RealmID != "realm-acme-prov" {
		t.Fatalf("expected RealmID 'realm-acme-prov', got %q", got.RealmID)
	}
	if got.IssuerURL != "http://localhost:8081/realms/realm-acme-prov" {
		t.Fatalf("expected IssuerURL, got %q", got.IssuerURL)
	}
	if got.Status != StatusReady {
		t.Fatalf("expected StatusReady, got %q", got.Status)
	}
}