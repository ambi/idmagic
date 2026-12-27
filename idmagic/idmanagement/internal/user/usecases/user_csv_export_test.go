package usecases

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	idmports "github.com/ambi/idmagic/idmagic/idmanagement/internal/ports"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

type exportArtifactStore struct {
	content []byte
}

func (s *exportArtifactStore) PutCSVArtifact(_ context.Context, tenantID string, _ time.Time, write func(io.Writer) error) (idmports.CSVArtifact, error) {
	var content bytes.Buffer
	if err := write(&content); err != nil {
		return idmports.CSVArtifact{}, err
	}
	s.content = append([]byte(nil), content.Bytes()...)
	digest := sha256.Sum256(s.content)
	return idmports.CSVArtifact{Ref: "artifact-1", TenantID: tenantID, SHA256: hex.EncodeToString(digest[:]), ByteSize: int64(len(s.content))}, nil
}

func (s *exportArtifactStore) OpenCSVArtifact(_ context.Context, tenantID, ref string) (io.ReadCloser, idmports.CSVArtifact, error) {
	digest := sha256.Sum256(s.content)
	return io.NopCloser(bytes.NewReader(s.content)), idmports.CSVArtifact{Ref: ref, TenantID: tenantID, SHA256: hex.EncodeToString(digest[:]), ByteSize: int64(len(s.content))}, nil
}

func (s *exportArtifactStore) PutCSVArtifactPages(context.Context, string, time.Time, func(func([]byte) error) error) (idmports.CSVArtifact, error) {
	return idmports.CSVArtifact{}, errors.New("not implemented")
}

func (s *exportArtifactStore) ReadCSVArtifactPage(context.Context, string, string, int) ([]byte, idmports.CSVArtifact, error) {
	return nil, idmports.CSVArtifact{}, errors.New("not implemented")
}

// 往復の保証を、小さな移行単位を超える規模で確かめる。少数の User では、
// ページングの継ぎ目で行を落とす実装が通ってしまう。
//
//spec:covers EX-IDMANAGEMENT-007-01: 10,000 件の User を機械可読ヘッダーでエクスポートし、無編集のまま preview すると全行 unchanged になること。
func TestExportUserCSVTenThousandRowsRoundTripAsUnchanged(t *testing.T) {
	ctx := importPlannerContext()
	repo := pgstore.NewUserRepository(t)
	createdAt := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	name, department := "'=SUM(1,1)\n既存'apostrophe", "Engineering"
	first := userdomain.User{
		ID: "00000000-0000-4000-8000-000000000000", TenantID: pgstore.ID("acme"),
		PreferredUsername: "user-00000", PasswordHash: "hash", Name: &name,
		EmailVerified: true, Roles: []string{"member", "support"},
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive, RequiredActions: []idmdomain.RequiredAction{idmdomain.RequiredActionUpdatePassword}},
		Attributes: map[string]userdomain.AttributeValue{
			"department": {Type: idmdomain.AttributeTypeString, String: &department},
		},
		CreatedAt: createdAt, UpdatedAt: createdAt,
	}
	repo.Seed(&first)
	if _, err := pgstore.DB(t).Exec(ctx, `
		INSERT INTO users (id, tenant_id, preferred_username, preferred_username_key, password_hash, name,
			email_verified, roles, lifecycle, attributes, created_at, updated_at)
		SELECT ('00000000-0000-4000-8000-' || lpad(n::text, 12, '0'))::uuid, tenant_id, username, username, password_hash, username,
			n % 2 = 0, roles, lifecycle, attributes, created_at, updated_at
		FROM users, generate_series(1, 9999) n, LATERAL (SELECT 'user-' || lpad(n::text, 5, '0') AS username) u
		WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}
	defs := []userdomain.UserAttributeDef{{Key: "department", Type: idmdomain.AttributeTypeString, Visibility: idmdomain.AttrVisibilityPrivate}}
	artifacts := &exportArtifactStore{}
	result, err := ExportUserCSV(ctx, UserCSVExportDeps{
		UserRepo: repo, SchemaReader: importSchemaReader{defs: defs}, Artifacts: artifacts,
	}, nil, "", idmdomain.DefaultCSVTransferPolicy(), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalRows != 10_000 || result.Artifact.Ref == "" || result.Artifact.ByteSize != int64(len(artifacts.content)) {
		t.Fatalf("result=%+v bytes=%d", result, len(artifacts.content))
	}

	var summary userdomain.UserImportPlanSummary
	_, err = PlanUserImport(ctx, UserImportPlanDeps{
		UserRepo: repo, SchemaReader: importSchemaReader{defs: defs}, OwnershipGuard: perUserImportOwnershipGuard{},
	}, bytes.NewReader(artifacts.content), idmdomain.DefaultCSVTransferPolicy(), func(row userdomain.UserImportRowPlan) error {
		summary.Observe(row)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.TotalRows != 10_000 || summary.UnchangedRows != 10_000 || summary.RejectedRows != 0 {
		t.Fatalf("summary=%+v", summary)
	}
	if !bytes.Contains(artifacts.content, []byte("''=SUM(1,1)")) {
		t.Fatalf("formula-safe apostrophe encoding missing from CSV prefix: %q", artifacts.content[:min(len(artifacts.content), 512)])
	}
}

// 上限を超えたエクスポートは失敗し、再インポートできない成功済み成果物を作らない。
// 成果物ストアが空のままであることを読むのは、書き終えてから失敗する実装と
// 区別するためである。
//
//spec:covers EX-IDMANAGEMENT-007-03: 生成結果が CsvTransferPolicy の上限を超える User エクスポートが失敗し、成果物を残さないこと。
func TestExportUserCSVUsesRequestedMachineColumnsAndPolicy(t *testing.T) {
	ctx := importPlannerContext()
	repo := pgstore.NewUserRepository(t)
	user := importPlannerUser(pgstore.ID("user-alice"), "alice")
	repo.Seed(user)
	artifacts := &exportArtifactStore{}
	policy := idmdomain.DefaultCSVTransferPolicy()
	result, err := ExportUserCSV(ctx, UserCSVExportDeps{
		UserRepo:     repo,
		SchemaReader: importSchemaReader{defs: []userdomain.UserAttributeDef{{Key: "department", Type: idmdomain.AttributeTypeString, Visibility: idmdomain.AttrVisibilityPrivate}}},
		Artifacts:    artifacts,
	}, []string{"id", "preferred_username", "required_actions", "attr:department"}, "active", policy, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalRows != 1 {
		t.Fatalf("result=%+v", result)
	}
	if got := string(artifacts.content); got != "id,preferred_username,required_actions,attr:department\n"+pgstore.ID("user-alice")+",alice,,Old\n" {
		t.Fatalf("csv=%q", got)
	}

	policy.MaxRows = 1
	repo.Seed(importPlannerUser(pgstore.ID("user-bob"), "bob"))
	overflow := &exportArtifactStore{}
	_, err = ExportUserCSV(ctx, UserCSVExportDeps{
		UserRepo:     repo,
		SchemaReader: importSchemaReader{defs: []userdomain.UserAttributeDef{{Key: "department", Type: idmdomain.AttributeTypeString, Visibility: idmdomain.AttrVisibilityPrivate}}},
		Artifacts:    overflow,
	}, []string{"id", "preferred_username"}, "", policy, time.Now().UTC())
	var csvErr *idmdomain.CSVError
	if !errors.As(err, &csvErr) || csvErr.Code != idmdomain.CSVErrorTooManyRows {
		t.Fatalf("err=%v", err)
	}
	// 「再インポートできない成功済み成果物を作らない」。途中まで書いた内容が
	// 成果物として残れば、上限を超えた CSV がそのまま持ち出せてしまう。
	if len(overflow.content) != 0 {
		t.Fatalf("上限を超えたエクスポートが %d byte の成果物を残した", len(overflow.content))
	}
}
