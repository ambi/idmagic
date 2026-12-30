// Package db_postgres は、管理の構成の設定と本人の識別子の PostgreSQL の保存先である。
package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/jackc/pgx/v5"
)

// Repository は一つのテナントに限った保存先である。
type Repository struct {
	DB       DBTX
	TenantID string
}

// Version は設定の版を返す。まだ保存していなければ 0 である。
func (r Repository) Version(ctx context.Context) (int64, error) {
	version, err := New(r.DB).FindSettingsVersion(ctx, r.TenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return version, err
}

// Find は設定と版を返す。まだ保存していなければ、空の設定と 0 を返す。
func (r Repository) Find(ctx context.Context) (mcpgatewaydomain.Settings, int64, error) {
	var settings mcpgatewaydomain.Settings
	row, err := New(r.DB).FindSettings(ctx, r.TenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return settings, 0, nil
	}
	if err != nil {
		return settings, 0, err
	}
	if err := json.Unmarshal(row.Document, &settings); err != nil {
		return settings, 0, fmt.Errorf("decode gateway settings: %w", err)
	}
	return settings, row.Version, settings.Validate()
}

// Save は、保存済みの版が version のままなら設定を置き換え、新しい版を返す。
func (r Repository) Save(ctx context.Context, settings mcpgatewaydomain.Settings, version int64, actor string, now time.Time) (int64, error) {
	if err := settings.Validate(); err != nil {
		return 0, err
	}
	document, err := json.Marshal(settings)
	if err != nil {
		return 0, err
	}
	queries := New(r.DB)
	var saved int64
	if version == 0 {
		saved, err = queries.InsertSettings(ctx, InsertSettingsParams{TenantID: r.TenantID, Document: document, UpdatedBy: actor, UpdatedAt: now})
	} else {
		saved, err = queries.UpdateSettings(ctx, UpdateSettingsParams{TenantID: r.TenantID, Version: version, Document: document, UpdatedBy: actor, UpdatedAt: now})
	}
	if err != nil {
		return 0, err
	}
	if saved == 0 {
		return 0, mcpgatewaydomain.ErrSettingsConflict
	}
	return version + 1, nil
}

// SaveSubject は、接続の本人を表すクレームの値を、管理者の一覧のために保存する (REQ-MCPGATEWAY-037)。
func (r Repository) SaveSubject(ctx context.Context, userID, subject string) error {
	return New(r.DB).SaveSubject(ctx, SaveSubjectParams{TenantID: r.TenantID, UserID: userID, Subject: subject})
}

// Subjects は本人の UUID ごとに、本人を表すクレームの値を返す。
func (r Repository) Subjects(ctx context.Context) (map[string]string, error) {
	rows, err := New(r.DB).ListSubjects(ctx, r.TenantID)
	if err != nil {
		return nil, err
	}
	subjects := make(map[string]string, len(rows))
	for _, row := range rows {
		subjects[row.UserID] = row.Subject
	}
	return subjects, nil
}

// DeleteSubject は本人を表すクレームの値を消す。
func (r Repository) DeleteSubject(ctx context.Context, userID string) error {
	return New(r.DB).DeleteSubject(ctx, DeleteSubjectParams{TenantID: r.TenantID, UserID: userID})
}
