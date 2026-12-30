package testing_contract

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// SchemaFixture の TenantA と TenantB は、呼び出しごとに新しい、スキーマのないテナントである。
type SchemaFixture struct {
	Schemas groupports.TenantGroupAttributeSchemaRepository
	TenantA string
	TenantB string
	Now     time.Time
}

var errNoChange = errors.New("contract: no change")

// RunAttributeSchema は、テナントの Group 属性スキーマの保存先の約束を検査する。Group の作成と更新は、読み出した
// スキーマで属性を検証する。
//
//spec:covers REQ-IDMANAGEMENT-024, REQ-IDMANAGEMENT-061: Group 属性スキーマの属性の鍵、表示名、型、複数値、必須と時刻を読み戻し、別のテナントからは見つからず、更新が失敗すれば何も変えず、削除でスキーマのない状態へ戻ること。
func RunAttributeSchema(t *testing.T, newFixture func(*testing.T) SchemaFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := context.Background()
	if got, err := f.Schemas.FindByTenant(ctx, f.TenantA); err != nil || got != nil {
		t.Fatalf("保存の前の FindByTenant = (%+v, %v)", got, err)
	}
	schema := &groupdomain.TenantGroupAttributeSchema{
		TenantID: f.TenantA,
		Attributes: []groupdomain.GroupAttributeDef{
			{Key: "cost_center", Label: "Cost center", Type: idmdomain.AttributeTypeString, MultiValued: true, Required: true},
			{Key: "headcount", Label: "Headcount", Type: idmdomain.AttributeTypeNumber, MultiValued: true, Required: true},
		},
		CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Second),
	}
	testing_roundtrip.RequireFullyPopulated(t, *schema)
	if err := testing_put.GroupAttributeSchema(ctx, f.Schemas, schema); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Schemas.FindByTenant(ctx, f.TenantA)
	if err != nil || got == nil {
		t.Fatalf("FindByTenant = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *schema, *got)
	testing_invariants.RequireRejected(t, *schema,
		func(s *groupdomain.TenantGroupAttributeSchema) error {
			return testing_put.GroupAttributeSchema(ctx, f.Schemas, s)
		},
		func() (*groupdomain.TenantGroupAttributeSchema, error) { return f.Schemas.FindByTenant(ctx, f.TenantA) })
	testing_invariants.RequireRejected(t, *schema,
		func(s *groupdomain.TenantGroupAttributeSchema) error {
			_, err := f.Schemas.Update(ctx, f.TenantA, func(*groupdomain.TenantGroupAttributeSchema) (*groupdomain.TenantGroupAttributeSchema, error) {
				return s, nil
			})
			return err
		},
		func() (*groupdomain.TenantGroupAttributeSchema, error) { return f.Schemas.FindByTenant(ctx, f.TenantA) })
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Schemas.Update(ctx, f.TenantA, func(current *groupdomain.TenantGroupAttributeSchema) (*groupdomain.TenantGroupAttributeSchema, error) {
			during()
			return current, nil
		})
		return err
	})
	if leaked, err := f.Schemas.FindByTenant(ctx, f.TenantB); err != nil || leaked != nil {
		t.Fatalf("別のテナントの FindByTenant = (%+v, %v)", leaked, err)
	}
	if _, err := f.Schemas.Update(ctx, f.TenantA, func(current *groupdomain.TenantGroupAttributeSchema) (*groupdomain.TenantGroupAttributeSchema, error) {
		current.Attributes = nil
		return nil, errNoChange
	}); !errors.Is(err, errNoChange) {
		t.Fatalf("失敗する Update: %v", err)
	}
	updated, err := f.Schemas.Update(ctx, f.TenantA, func(current *groupdomain.TenantGroupAttributeSchema) (*groupdomain.TenantGroupAttributeSchema, error) {
		if current == nil || len(current.Attributes) != 2 {
			t.Fatalf("Update に渡った現在の値 = %+v、失敗した Update の前の値のはず", current)
		}
		next := *current
		next.Attributes = current.Attributes[:1]
		next.UpdatedAt = f.Now.Add(time.Hour)
		return &next, nil
	})
	if err != nil || updated == nil {
		t.Fatalf("Update = (%+v, %v)", updated, err)
	}
	if got, err := f.Schemas.FindByTenant(ctx, f.TenantA); err != nil || got == nil || len(got.Attributes) != 1 || got.Attributes[0].Key != "cost_center" {
		t.Fatalf("更新した後のスキーマ = (%+v, %v)", got, err)
	}
	if err := f.Schemas.Delete(ctx, f.TenantB); err != nil {
		t.Fatalf("別のテナントの Delete: %v", err)
	}
	if got, err := f.Schemas.FindByTenant(ctx, f.TenantA); err != nil || got == nil {
		t.Fatalf("別のテナントの Delete の後のスキーマ = (%+v, %v)、残るはず", got, err)
	}
	if err := f.Schemas.Delete(ctx, f.TenantA); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got, err := f.Schemas.FindByTenant(ctx, f.TenantA); err != nil || got != nil {
		t.Fatalf("削除した後の FindByTenant = (%+v, %v)", got, err)
	}
}
