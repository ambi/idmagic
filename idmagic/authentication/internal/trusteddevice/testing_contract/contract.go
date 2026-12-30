// Package testing_contract defines the shared trusted-device repository contract.
package testing_contract

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/security/entropy"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"

	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	trusteddeviceports "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type Fixture struct {
	Repository trusteddeviceports.TrustedDeviceRepository
	TenantID   string
	UserID     string
	Now        time.Time
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := context.Background()
	device, cookie, err := trusteddevicedomain.NewTrustedDevice(f.TenantID, f.UserID, "Chrome", 24*time.Hour, f.Now, entropy.Crypto())
	if err != nil {
		t.Fatal(err)
	}
	selector, verifier, ok := trusteddevicedomain.ParseCookie(cookie)
	if !ok || selector != device.Selector {
		t.Fatalf("ParseCookie(%q): selector=%q ok=%v", cookie, selector, ok)
	}
	if err := f.Repository.Create(ctx, device); err != nil {
		t.Fatalf("Save: %v", err)
	}
	bySelector, err := f.Repository.FindBySelector(ctx, f.TenantID, device.Selector)
	if err != nil || bySelector == nil || !bySelector.VerifierMatches(verifier) {
		t.Fatalf("FindBySelector = (%+v, %v)", bySelector, err)
	}
	byID, err := f.Repository.FindByID(ctx, f.TenantID, f.UserID, device.ID)
	if err != nil || byID == nil || byID.ID != device.ID {
		t.Fatalf("FindByID = (%+v, %v)", byID, err)
	}
	testing_invariants.RequireRejected(t, *device, func(d *trusteddevicedomain.TrustedDevice) error { return f.Repository.Create(ctx, d) }, func() (*trusteddevicedomain.TrustedDevice, error) {
		return f.Repository.FindByID(ctx, f.TenantID, f.UserID, device.ID)
	})
	recreated := *device
	recreated.Label = "Recreated"
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(d *trusteddevicedomain.TrustedDevice) error { return f.Repository.Create(ctx, d) }, func() (*trusteddevicedomain.TrustedDevice, error) {
		return f.Repository.FindByID(ctx, f.TenantID, f.UserID, device.ID)
	})
	rotated := *byID
	rotated.VerifierHash, rotated.LastUsedAt = trusteddevicedomain.HashVerifier("rotated"), f.Now.Add(time.Second)
	testing_invariants.RequireRejected(t, rotated, func(d *trusteddevicedomain.TrustedDevice) error {
		_, err := f.Repository.SaveRotation(ctx, d)
		return err
	}, func() (*trusteddevicedomain.TrustedDevice, error) {
		return f.Repository.FindByID(ctx, f.TenantID, f.UserID, device.ID)
	})
	foreign := rotated
	foreign.TenantID = f.UserID
	if saved, err := f.Repository.SaveRotation(ctx, &foreign); err != nil || saved {
		t.Fatalf("SaveRotation from another tenant = (%v, %v), want false", saved, err)
	}
	if saved, err := f.Repository.SaveRotation(ctx, &rotated); err != nil || !saved {
		t.Fatalf("SaveRotation = (%v, %v), want true", saved, err)
	}
	if got, err := f.Repository.FindByID(ctx, f.TenantID, f.UserID, device.ID); err != nil || got == nil || !got.VerifierMatches("rotated") || !got.LastUsedAt.Equal(rotated.LastUsedAt) {
		t.Fatalf("FindByID after SaveRotation = (%+v, %v)", got, err)
	}
	list, err := f.Repository.ListActiveByUser(ctx, f.TenantID, f.UserID, f.Now)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListActiveByUser = (%+v, %v)", list, err)
	}
	single, _, err := trusteddevicedomain.NewTrustedDevice(f.TenantID, f.UserID, "Firefox", 24*time.Hour, f.Now, entropy.Crypto())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Repository.Create(ctx, single); err != nil {
		t.Fatalf("Save: %v", err)
	}
	single.Revoke(spec.TrustedDeviceSelfRevoke, f.Now)
	testing_invariants.RequireRejected(t, *single, func(d *trusteddevicedomain.TrustedDevice) error {
		_, err := f.Repository.SaveRevocation(ctx, d)
		return err
	}, func() (*trusteddevicedomain.TrustedDevice, error) {
		return f.Repository.FindByID(ctx, f.TenantID, f.UserID, single.ID)
	})
	foreign = *single
	foreign.TenantID = f.UserID
	if saved, err := f.Repository.SaveRevocation(ctx, &foreign); err != nil || saved {
		t.Fatalf("SaveRevocation from another tenant = (%v, %v), want false", saved, err)
	}
	if saved, err := f.Repository.SaveRevocation(ctx, single); err != nil || !saved {
		t.Fatalf("SaveRevocation = (%v, %v), want true", saved, err)
	}
	later := f.Now.Add(time.Second)
	again := *single
	again.RevokedAt = &later
	if saved, err := f.Repository.SaveRevocation(ctx, &again); err != nil || saved {
		t.Fatalf("SaveRevocation of a revoked device = (%v, %v), want false", saved, err)
	}
	if got, err := f.Repository.FindByID(ctx, f.TenantID, f.UserID, single.ID); err != nil || got == nil || got.RevokedAt == nil || !got.RevokedAt.Equal(f.Now) || got.RevokeReason == nil || *got.RevokeReason != spec.TrustedDeviceSelfRevoke {
		t.Fatalf("FindByID after SaveRevocation = (%+v, %v)", got, err)
	}
	revoked, err := f.Repository.RevokeAllForUser(ctx, f.TenantID, f.UserID, spec.TrustedDeviceAdminRevoke, f.Now.Add(time.Minute))
	if err != nil || len(revoked) != 1 {
		t.Fatalf("RevokeAllForUser: %v", err)
	}
	// 失効の前に読んだ値の保存は、失効を取り消さない。
	stale := rotated
	stale.VerifierHash = trusteddevicedomain.HashVerifier("stale")
	if saved, err := f.Repository.SaveRotation(ctx, &stale); err != nil || saved {
		t.Fatalf("SaveRotation of a revoked device = (%v, %v), want false", saved, err)
	}
	if got, err := f.Repository.FindByID(ctx, f.TenantID, f.UserID, device.ID); err != nil || got == nil || got.RevokedAt == nil || !got.VerifierMatches("rotated") {
		t.Fatalf("a stale rotation changed the revoked device: (%+v, %v)", got, err)
	}
	if list, err := f.Repository.ListActiveByUser(ctx, f.TenantID, f.UserID, f.Now.Add(time.Minute)); err != nil || len(list) != 0 {
		t.Fatalf("active devices after revoke = (%+v, %v)", list, err)
	}
	if err := f.Repository.DeleteAllForSub(ctx, f.UserID); err != nil {
		t.Fatalf("DeleteAllForSub: %v", err)
	}
}
