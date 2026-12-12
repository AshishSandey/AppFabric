package tenant

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestClientAndTenantMapping(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	svc := NewService(store)

	// 1. Create a client
	client, err := svc.CreateClient(ctx, CreateClientInput{
		Slug: "acme-corp",
		Name: "Acme Corporation",
	})
	if err != nil {
		t.Fatalf("CreateClient failed: %v", err)
	}
	if client.ID == "" || client.Slug != "acme-corp" || client.Name != "Acme Corporation" {
		t.Fatalf("unexpected client: %+v", client)
	}

	// Duplicate client slug returns ErrExists
	if _, err := svc.CreateClient(ctx, CreateClientInput{Slug: "acme-corp", Name: "Dup"}); !errors.Is(err, ErrExists) {
		t.Fatalf("expected ErrExists for duplicate client slug, got %v", err)
	}

	// GetClient & ListClients
	gotClient, err := store.GetClient(ctx, client.ID)
	if err != nil {
		t.Fatalf("GetClient failed: %v", err)
	}
	if gotClient.Slug != "acme-corp" {
		t.Fatalf("gotClient.Slug = %q, want acme-corp", gotClient.Slug)
	}
	clients, err := store.ListClients(ctx)
	if err != nil || len(clients) != 1 {
		t.Fatalf("ListClients = (%d, %v), want (1, nil)", len(clients), err)
	}

	// 2. Create tenant linked to client with explicit isolation_mode
	ten, err := svc.Create(ctx, CreateInput{
		ClientID:      client.ID,
		Slug:          "acme-prod",
		Name:          "Acme Production",
		IsolationMode: IsolationDedicated,
	})
	if err != nil {
		t.Fatalf("Create tenant failed: %v", err)
	}
	if ten.ClientID != client.ID {
		t.Fatalf("ten.ClientID = %q, want %q", ten.ClientID, client.ID)
	}
	if ten.IsolationMode != IsolationDedicated {
		t.Fatalf("ten.IsolationMode = %q, want %q", ten.IsolationMode, IsolationDedicated)
	}

	// 3. Create legacy bootstrap tenant without client_id defaults isolation_mode to shared_pool
	legacy, err := svc.Create(ctx, CreateInput{
		Slug: "legacy-tenant",
		Name: "Legacy Tenant",
	})
	if err != nil {
		t.Fatalf("Create legacy tenant failed: %v", err)
	}
	if legacy.ClientID != "" {
		t.Fatalf("legacy.ClientID = %q, want empty", legacy.ClientID)
	}
	if legacy.IsolationMode != IsolationSharedPool {
		t.Fatalf("legacy.IsolationMode = %q, want %q", legacy.IsolationMode, IsolationSharedPool)
	}

	// 4. Reject unknown client_id
	if _, err := svc.Create(ctx, CreateInput{
		ClientID: "cli_missing",
		Slug:     "bad-client-tenant",
		Name:     "Bad Client",
	}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid for unknown client_id, got %v", err)
	}

	// 5. Reject invalid isolation_mode
	if _, err := svc.Create(ctx, CreateInput{
		ClientID:      client.ID,
		Slug:          "bad-mode-tenant",
		Name:          "Bad Mode",
		IsolationMode: IsolationMode("invalid_mode"),
	}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid for invalid isolation_mode, got %v", err)
	}

	// Verify CreatedAt is populated
	if time.Since(client.CreatedAt) > time.Minute {
		t.Fatalf("unexpected CreatedAt: %v", client.CreatedAt)
	}
}
