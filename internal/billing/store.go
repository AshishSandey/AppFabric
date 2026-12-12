package billing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"control-plane/internal/subscription"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

const (
	BillingStatusActive    = "active"
	BillingStatusPastDue   = "past_due"
	BillingStatusSuspended = "suspended"
)

// TenantBillingAccount maps an AppFabric tenant ID (and OpenMeter subject) to a Kill Bill account.
type TenantBillingAccount struct {
	TenantID          string    `gorm:"column:tenant_id;primaryKey;size:128" json:"tenant_id"`
	KillBillAccountID string    `gorm:"column:killbill_account_id;uniqueIndex;size:128;not null" json:"killbill_account_id"`
	BillingStatus     string    `gorm:"column:billing_status;size:32;not null;default:'active'" json:"billing_status"`
	UpdatedAt         time.Time `gorm:"column:updated_at;not null" json:"updated_at"`
}

func (TenantBillingAccount) TableName() string { return "tenant_billing_accounts" }

// BillingRollupCursor tracks the last OpenMeter window pushed to Kill Bill per (tenant, meter).
type BillingRollupCursor struct {
	TenantID       string    `gorm:"column:tenant_id;primaryKey;size:128" json:"tenant_id"`
	MeterSlug      string    `gorm:"column:meter_slug;primaryKey;size:128" json:"meter_slug"`
	LastWindowEnd  time.Time `gorm:"column:last_window_end;not null" json:"last_window_end"`
	LastTrackingID string    `gorm:"column:last_tracking_id;size:256;not null" json:"last_tracking_id"`
}

func (BillingRollupCursor) TableName() string { return "billing_rollup_cursors" }

// WebhookDelivery deduplicates Kill Bill notification webhook retries.
type WebhookDelivery struct {
	DeliveryID  string    `gorm:"column:delivery_id;primaryKey;size:128" json:"delivery_id"`
	EventType   string    `gorm:"column:event_type;size:64;not null" json:"event_type"`
	ProcessedAt time.Time `gorm:"column:processed_at;not null" json:"processed_at"`
}

func (WebhookDelivery) TableName() string { return "webhook_deliveries" }

// OpenGORMDB opens a GORM handle using Postgres (if dsn starts with postgres:// or host=) or pure-Go SQLite.
func OpenGORMDB(dsn string) (*gorm.DB, error) {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		trimmed = "file:appfabric_billing?mode=memory&cache=shared"
	}
	var dialector gorm.Dialector
	if strings.HasPrefix(trimmed, "postgres://") || strings.HasPrefix(trimmed, "postgresql://") || strings.Contains(trimmed, "host=") {
		dialector = postgres.Open(trimmed)
	} else {
		dialector = sqlite.Open(trimmed)
	}
	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("open gorm db: %w", err)
	}
	if err := db.AutoMigrate(&TenantBillingAccount{}, &BillingRollupCursor{}, &WebhookDelivery{}); err != nil {
		return nil, fmt.Errorf("automigrate billing tables: %w", err)
	}
	return db, nil
}

// Store persists the Kill Bill bridge tables using GORM with tenant scope enforcement.
type Store struct {
	db *gorm.DB
}

// NewStore creates a GORM-backed billing store.
func NewStore(db *gorm.DB) *Store {
	return &Store{db: db}
}

func authorizeTenantScope(ctx context.Context, tenantID string) error {
	scope, ok := subscription.ScopeFromContext(ctx)
	if !ok {
		return subscription.ErrUnauthorized
	}
	switch scope.Role {
	case subscription.RoleOperator, subscription.RoleComponent:
		return nil
	case subscription.RoleTenant:
		if scope.TenantID == "" || scope.TenantID != tenantID {
			return subscription.ErrForbidden
		}
		return nil
	default:
		return subscription.ErrForbidden
	}
}

func authorizeOperatorScope(ctx context.Context) error {
	scope, ok := subscription.ScopeFromContext(ctx)
	if !ok {
		return subscription.ErrUnauthorized
	}
	if scope.Role != subscription.RoleOperator {
		return subscription.ErrForbidden
	}
	return nil
}

// UpsertAccount creates or updates the tenant <-> Kill Bill account mapping.
func (s *Store) UpsertAccount(ctx context.Context, acct TenantBillingAccount) error {
	if err := authorizeTenantScope(ctx, acct.TenantID); err != nil {
		return err
	}
	if acct.BillingStatus == "" {
		acct.BillingStatus = BillingStatusActive
	}
	acct.UpdatedAt = time.Now().UTC()
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "tenant_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"killbill_account_id", "billing_status", "updated_at"}),
	}).Create(&acct).Error
}

// GetAccount fetches a tenant's billing account mapping, enforcing tenant scope.
func (s *Store) GetAccount(ctx context.Context, tenantID string) (TenantBillingAccount, error) {
	if err := authorizeTenantScope(ctx, tenantID); err != nil {
		return TenantBillingAccount{}, err
	}
	var acct TenantBillingAccount
	err := s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).First(&acct).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return TenantBillingAccount{}, subscription.ErrNotFound
	}
	return acct, err
}

// GetAccountByKillBillID looks up a tenant mapping by Kill Bill account ID (operator only).
func (s *Store) GetAccountByKillBillID(ctx context.Context, kbAccountID string) (TenantBillingAccount, error) {
	if err := authorizeOperatorScope(ctx); err != nil {
		return TenantBillingAccount{}, err
	}
	var acct TenantBillingAccount
	err := s.db.WithContext(ctx).Where("killbill_account_id = ?", kbAccountID).First(&acct).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return TenantBillingAccount{}, subscription.ErrNotFound
	}
	return acct, err
}

// ListActiveAccounts returns all non-suspended billing accounts for rollup sync (operator only).
func (s *Store) ListActiveAccounts(ctx context.Context) ([]TenantBillingAccount, error) {
	if err := authorizeOperatorScope(ctx); err != nil {
		return nil, err
	}
	var accts []TenantBillingAccount
	err := s.db.WithContext(ctx).Where("billing_status <> ?", BillingStatusSuspended).Find(&accts).Error
	return accts, err
}

// GetRollupCursor returns the rollup cursor for (tenantID, meterSlug), or zero cursor if none exists.
func (s *Store) GetRollupCursor(ctx context.Context, tenantID, meterSlug string) (BillingRollupCursor, bool, error) {
	if err := authorizeOperatorScope(ctx); err != nil {
		return BillingRollupCursor{}, false, err
	}
	var cur BillingRollupCursor
	err := s.db.WithContext(ctx).Where("tenant_id = ? AND meter_slug = ?", tenantID, meterSlug).First(&cur).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return BillingRollupCursor{}, false, nil
	}
	if err != nil {
		return BillingRollupCursor{}, false, err
	}
	return cur, true, nil
}

// SaveRollupCursor advances the high-watermark for (tenantID, meterSlug).
func (s *Store) SaveRollupCursor(ctx context.Context, cur BillingRollupCursor) error {
	if err := authorizeOperatorScope(ctx); err != nil {
		return err
	}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "meter_slug"}},
		DoUpdates: clause.AssignmentColumns([]string{"last_window_end", "last_tracking_id"}),
	}).Create(&cur).Error
}

// RecordWebhookDelivery atomically records a delivery ID, returning (true, nil) if newly recorded or (false, nil) if duplicate.
func (s *Store) RecordWebhookDelivery(ctx context.Context, deliveryID, eventType string) (bool, error) {
	var inserted bool
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing WebhookDelivery
		err := tx.Where("delivery_id = ?", deliveryID).First(&existing).Error
		if err == nil {
			inserted = false
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		rec := WebhookDelivery{
			DeliveryID:  deliveryID,
			EventType:   eventType,
			ProcessedAt: time.Now().UTC(),
		}
		if err := tx.Create(&rec).Error; err != nil {
			return err
		}
		inserted = true
		return nil
	})
	return inserted, err
}
