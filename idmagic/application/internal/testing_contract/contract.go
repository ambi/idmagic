// Package testing_contract defines the shared application persistence contract.
// 約束ごとに関数を分け、頼るユースケースの判定と支える要件を各関数の注記に書く。
package testing_contract

import (
	"context"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
)

// Fixture の ClientID は TenantA の、どのアプリケーションにも結び付いていない OIDC クライアントである。UserID と GroupID は
// TenantA の主体である。NewID はアプリケーションとアイコンの ID に使う UUID を返す。
type Fixture struct {
	Applications appports.ApplicationRepository
	Icons        appports.ApplicationIconStore
	Assignments  appports.AssignmentRepository
	Orderings    appports.ApplicationOrderingRepository
	Categories   appports.ApplicationCategoryRepository
	TenantA      string
	TenantB      string
	CategoryA    string
	CategoryB    string
	ClientID     string
	UserID       string
	GroupID      string
	Now          time.Time
	NewID        func() string
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"カテゴリ", categories},
		{"アプリケーションの往復", applicationRoundTrip},
		{"アプリケーションのテナント", applicationTenant},
		{"アプリケーションの更新", applicationUpdate},
		{"アプリケーションの一覧", applicationPages},
		{"カテゴリの除去", applicationRemoveCategory},
		{"アイコン", iconStore},
		{"割り当て", assignments},
		{"並び順", orderings},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

// categories は、カテゴリの並び、テナントの分離、複製、削除を確かめる。
//
//spec:covers REQ-APPLICATION-015: カテゴリを位置の順に一覧し、別のテナントからは見つからず、削除の後は見つからないこと。
func categories(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	categories := []*appdomain.ApplicationCategory{
		{TenantID: f.TenantA, ID: f.CategoryA, Name: "Beta", Position: 2, CreatedAt: f.Now, UpdatedAt: f.Now},
		{TenantID: f.TenantA, ID: f.CategoryB, Name: "Alpha", Position: 1, CreatedAt: f.Now, UpdatedAt: f.Now},
	}
	for _, category := range categories {
		if err := f.Categories.Create(ctx, category); err != nil {
			t.Fatalf("Save(%q): %v", category.ID, err)
		}
	}
	listed, err := f.Categories.ListAll(ctx, f.TenantA)
	if err != nil || len(listed) != 2 || listed[0].ID != f.CategoryB || listed[1].ID != f.CategoryA {
		t.Fatalf("ListAll = (%+v, %v)", listed, err)
	}
	found, err := f.Categories.FindByID(ctx, f.TenantA, f.CategoryA)
	if err != nil || found == nil || found.Name != "Beta" {
		t.Fatalf("FindByID = (%+v, %v)", found, err)
	}
	if leaked, err := f.Categories.FindByID(ctx, f.TenantB, f.CategoryA); err != nil || leaked != nil {
		t.Fatalf("other tenant FindByID = (%+v, %v)", leaked, err)
	}
	if missing, err := f.Categories.FindByID(ctx, f.TenantA, "missing"); err != nil || missing != nil {
		t.Fatalf("UUID でない ID の FindByID = (%+v, %v)", missing, err)
	}
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Categories.Update(ctx, f.TenantA, f.CategoryA, func(*appdomain.ApplicationCategory) (bool, error) { during(); return true, nil })
		return err
	})
	recreated := *found
	recreated.Name = "Recreated"
	testing_invariants.RequireCreateKeepsExisting(t, &recreated,
		func(c *appdomain.ApplicationCategory) error { return f.Categories.Create(ctx, c) },
		func() (*appdomain.ApplicationCategory, error) {
			return f.Categories.FindByID(ctx, f.TenantA, f.CategoryA)
		})
	found.Name = "mutated"
	again, err := f.Categories.FindByID(ctx, f.TenantA, f.CategoryA)
	if err != nil || again == nil || again.Name != "Beta" {
		t.Fatalf("stored category aliased caller memory: (%+v, %v)", again, err)
	}
	if err := f.Categories.Delete(ctx, f.TenantA, f.CategoryA); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if deleted, err := f.Categories.FindByID(ctx, f.TenantA, f.CategoryA); err != nil || deleted != nil {
		t.Fatalf("FindByID after Delete = (%+v, %v)", deleted, err)
	}
}
