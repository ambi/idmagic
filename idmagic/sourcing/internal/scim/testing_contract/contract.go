// Package testing_contract defines the shared SCIM reference repository contract.
package testing_contract

import (
	"context"
	"errors"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"

	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"
)

type Fixture struct {
	Repository scimports.ScimRepository
	TenantID   string
	UserID     string
	GroupID    string
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := context.Background()
	userRef := &scimports.ScimUserRef{TenantID: f.TenantID, ScimID: "scim-user-contract", UserID: f.UserID, SourceTokenID: "source-token"}
	if err := f.Repository.CreateUserRef(ctx, userRef); err != nil {
		t.Fatalf("CreateUserRef: %v", err)
	}
	if got, err := f.Repository.FindUserRefByScimID(ctx, f.TenantID, userRef.ScimID); err != nil || got == nil || got.UserID != f.UserID {
		t.Fatalf("FindUserRefByScimID = (%+v, %v)", got, err)
	}
	if got, err := f.Repository.FindUserRefByUserID(ctx, f.TenantID, f.UserID); err != nil || got == nil || got.ScimID != userRef.ScimID {
		t.Fatalf("FindUserRefByUserID = (%+v, %v)", got, err)
	}
	userRef.SourceAnchor = "MDEyMzQ1Njc4OWFiY2RlZg=="
	if err := f.Repository.SetUserSourceAnchor(ctx, *userRef); err != nil {
		t.Fatal(err)
	}
	got, err := f.Repository.FindUserRefByAnchor(ctx, f.TenantID, userRef.SourceTokenID, userRef.SourceAnchor)
	if err != nil || got == nil || got.UserID != userRef.UserID {
		t.Fatalf("source reference=%+v %v", got, err)
	}
	if wrong, err := f.Repository.FindUserRefByAnchor(ctx, f.TenantID, "other-token", userRef.SourceAnchor); err != nil || wrong != nil {
		t.Fatalf("another source reference=%+v %v", wrong, err)
	}
	duplicate := *userRef
	duplicate.ScimID = "duplicate"
	if err := f.Repository.CreateUserRef(ctx, &duplicate); !errors.Is(err, scimports.ErrSourceConflict) {
		t.Fatalf("duplicate anchor=%v", err)
	}
	changed := *userRef
	changed.SourceAnchor = "ESIzRFVmd4iZqrvM3e7/AA=="
	if err := f.Repository.SetUserSourceAnchor(ctx, changed); !errors.Is(err, scimports.ErrSourceConflict) {
		t.Fatalf("changed source anchor=%v", err)
	}
	userRef.DelegationConnectorID, userRef.DelegationExternalID = "connector", "guid"
	if err := f.Repository.SetUserDelegation(ctx, *userRef); err != nil {
		t.Fatal(err)
	}
	if err := f.Repository.SetUserDelegation(ctx, *userRef); !errors.Is(err, scimports.ErrSourceConflict) {
		t.Fatalf("stale delegation=%v", err)
	}
	got, err = f.Repository.FindUserRefByUserID(ctx, f.TenantID, f.UserID)
	if err != nil || got == nil || got.DelegationConnectorID != "connector" || got.DelegationRevision != 1 {
		t.Fatalf("delegation=%+v %v", got, err)
	}
	got.DelegationConnectorID, got.DelegationExternalID = "", ""
	if err := f.Repository.SetUserDelegation(ctx, *got); err != nil {
		t.Fatal(err)
	}
	got, err = f.Repository.FindUserRefByScimID(ctx, f.TenantID, userRef.ScimID)
	if err != nil || got == nil || got.DelegationConnectorID != "" || got.DelegationRevision != 2 || got.SourceAnchor != userRef.SourceAnchor {
		t.Fatalf("unlinked reference=%+v %v", got, err)
	}
	groupRef := &scimports.ScimGroupRef{TenantID: f.TenantID, ScimID: "scim-group-contract", GroupID: f.GroupID}
	if err := f.Repository.CreateGroupRef(ctx, groupRef); err != nil {
		t.Fatalf("CreateGroupRef: %v", err)
	}
	if got, err := f.Repository.FindGroupRefByGroupID(ctx, f.TenantID, f.GroupID); err != nil || got == nil || got.ScimID != groupRef.ScimID {
		t.Fatalf("FindGroupRefByGroupID = (%+v, %v)", got, err)
	}
	// 作成は既存の対応を拒み、別の利用者や Group へ付け替えない。
	recreatedUser := &scimports.ScimUserRef{TenantID: f.TenantID, ScimID: userRef.ScimID, UserID: f.UserID, SourceTokenID: "another-token"}
	testing_invariants.RequireCreateKeepsExisting(t, recreatedUser,
		func(ref *scimports.ScimUserRef) error { return f.Repository.CreateUserRef(ctx, ref) },
		func() (*scimports.ScimUserRef, error) {
			return f.Repository.FindUserRefByScimID(ctx, f.TenantID, userRef.ScimID)
		})
	if err := f.Repository.CreateGroupRef(ctx, groupRef); err == nil {
		t.Fatal("既存の Group の対応の CreateGroupRef に成功した")
	}
	if err := f.Repository.DeleteUserRef(ctx, f.TenantID, userRef.ScimID); err != nil {
		t.Fatalf("DeleteUserRef: %v", err)
	}
	if err := f.Repository.DeleteGroupRef(ctx, f.TenantID, groupRef.ScimID); err != nil {
		t.Fatalf("DeleteGroupRef: %v", err)
	}
}
