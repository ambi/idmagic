// Package testing_contract defines the shared OAuth 2.0 persistence contract.
package testing_contract

import (
	"context"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/testing_roundtrip"
)

type Fixture struct {
	DetailTypes oauthports.AuthorizationDetailTypeRepository
	TenantA     string
	TenantB     string
	Now         time.Time
}

type NewFixture func(t *testing.T) Fixture

// Run は、認可詳細の種類の保存、テナントの分離、複製、削除を確かめる。
//
//spec:covers REQ-OAUTH2-051, REQ-OAUTH2-053: 登録した認可詳細の種類の説明、雛形、状態、スキーマ、影響度をすべて読み戻し、別のテナントからは見つからず、削除の後は見つからないこと。
func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := context.Background()
	detailType := &oauthdomain.AuthorizationDetailType{
		TenantID: f.TenantA, Type: "payment_initiation", Description: "Payment initiation details",
		DisplayTemplate: "Pay {{.amount}}", State: oauthdomain.DetailTypeEnabled,
		Schema: oauthdomain.AuthorizationDetailsSchema{Rules: []oauthdomain.AuthorizationDetailFieldRule{
			{Name: "currency", Semantics: oauthdomain.DetailFieldEnum, Required: true, Allowed: []string{"JPY", "USD"}},
		}},
		Impact:    &oauthdomain.PermissionImpact{Changes: "irreversible", PersonalData: new(true)},
		CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Minute),
	}
	// 認可要求の検証は読み出した種類の状態とスキーマで、同意の画面は表示の雛形と影響度で判定する。
	testing_roundtrip.RequireFullyPopulated(t, *detailType)
	if err := f.DetailTypes.Save(ctx, detailType); err != nil {
		t.Fatalf("Save: %v", err)
	}
	found, err := f.DetailTypes.FindByType(ctx, f.TenantA, detailType.Type)
	if err != nil || found == nil {
		t.Fatalf("FindByType = (%+v, %v)", found, err)
	}
	testing_roundtrip.AssertEqual(t, *detailType, *found)
	if leaked, err := f.DetailTypes.FindByType(ctx, f.TenantB, detailType.Type); err != nil || leaked != nil {
		t.Fatalf("other tenant FindByType = (%+v, %v)", leaked, err)
	}
	listed, err := f.DetailTypes.ListAll(ctx, f.TenantA)
	if err != nil || len(listed) != 1 || listed[0].Type != detailType.Type {
		t.Fatalf("ListAll = (%+v, %v)", listed, err)
	}
	found.Schema.Rules[0].Allowed[0] = "mutated"
	again, err := f.DetailTypes.FindByType(ctx, f.TenantA, detailType.Type)
	if err != nil || again == nil || again.Schema.Rules[0].Allowed[0] == "mutated" {
		t.Fatalf("stored value aliased caller memory: (%+v, %v)", again, err)
	}
	if err := f.DetailTypes.Delete(ctx, f.TenantA, detailType.Type); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if deleted, err := f.DetailTypes.FindByType(ctx, f.TenantA, detailType.Type); err != nil || deleted != nil {
		t.Fatalf("FindByType after Delete = (%+v, %v)", deleted, err)
	}
}
