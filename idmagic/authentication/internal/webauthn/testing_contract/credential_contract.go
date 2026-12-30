package testing_contract

import (
	"context"
	"errors"
	"testing"
	"time"

	webauthndomain "github.com/ambi/idmagic/idmagic/authentication/webauthn/domain"
	webauthnports "github.com/ambi/idmagic/idmagic/authentication/webauthn/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// CredentialFixture は資格情報の保存先と、記録を持てる二人のユーザーを渡す。
// PostgreSQL の user_id は users への外部キーなので、ユーザーは保存先ごとに用意する。
type CredentialFixture struct {
	Repo    webauthnports.WebAuthnCredentialRepository
	Context func(context.Context) context.Context
	Owner   string
	Other   string
	// Now は PostgreSQL の分解能に切り捨てた時刻である。
	Now time.Time
}

type NewCredentialFixture func(t *testing.T) CredentialFixture

// RunCredentialRepository は、保存済みの credential ID を本人と他人のどちらが保存しても
// ErrWebAuthnCredentialExists で拒否し、既存の記録を変えないことを検査する。
// 一意性を保存の制約に置くのは、登録の確定が事前に照会しても同時の確定を防げないためである。
func RunCredentialRepository(t *testing.T, newFixture NewCredentialFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := f.Context(context.Background())
	label := "Owner key"
	original := &webauthndomain.WebAuthnCredential{
		CredentialID: "Y3JlZC0x",
		UserID:       f.Owner,
		PublicKey:    "b3duZXIta2V5",
		SignCount:    7,
		Transports:   []string{"usb"},
		Label:        &label,
		CreatedAt:    f.Now,
	}
	if err := f.Repo.Create(ctx, original); err != nil {
		t.Fatalf("Save: %v", err)
	}

	for name, userID := range map[string]string{"another user": f.Other, "the owner": f.Owner} {
		otherLabel := "Claimed key"
		claim := &webauthndomain.WebAuthnCredential{
			CredentialID: original.CredentialID,
			UserID:       userID,
			PublicKey:    "Y2xhaW1lZC1rZXk",
			SignCount:    1000,
			Transports:   []string{"internal"},
			Label:        &otherLabel,
			CreatedAt:    f.Now.Add(time.Minute),
		}
		if err := f.Repo.Create(ctx, claim); !errors.Is(err, webauthnports.ErrWebAuthnCredentialExists) {
			t.Fatalf("Save by %s: err=%v, want ErrWebAuthnCredentialExists", name, err)
		}
		stored, err := f.Repo.FindByCredentialID(ctx, original.CredentialID)
		if err != nil || stored == nil {
			t.Fatalf("after Save by %s: credential=%v err=%v", name, stored, err)
		}
		if stored.UserID != f.Owner || stored.PublicKey != original.PublicKey || stored.SignCount != 7 ||
			stored.Label == nil || *stored.Label != label || stored.LastUsedAt != nil {
			t.Fatalf("Save by %s overwrote the record: %+v", name, stored)
		}
	}
	if claimed, err := f.Repo.ListBySub(ctx, f.Other); err != nil || len(claimed) != 0 {
		t.Fatalf("other user's credentials=%v err=%v, want none", claimed, err)
	}
}

// RunCredentialLifecycle は、資格情報のすべての項目を読み戻し、署名の回数と最後の利用を記録し、本人の削除と利用者の
// すべての削除がほかの利用者の資格情報に届かないことを検査する。認証は読み出した公開鍵と署名の回数で応答を検証し、
// 回数の後退を複製の兆候として拒む。
//
//spec:covers REQ-AUTHENTICATION-040, REQ-AUTHENTICATION-038: 資格情報の公開鍵、署名の回数、転送、AAGUID、表示名、バックアップの状態、時刻を読み戻し、署名の回数と最後の利用を記録し、削除は指定した利用者の資格情報だけを消すこと。
func RunCredentialLifecycle(t *testing.T, newFixture NewCredentialFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := f.Context(context.Background())
	aaguid, label, lastUsed := "aaguid-1", "Laptop", f.Now.Add(time.Second)
	full := &webauthndomain.WebAuthnCredential{
		CredentialID: "bGlmZWN5Y2xlLTE", UserID: f.Owner, PublicKey: "cHVibGljLWtleQ", SignCount: 3, Transports: []string{"usb", "nfc"},
		AAGUID: &aaguid, Label: &label, BackupEligible: true, BackupState: true, CreatedAt: f.Now, LastUsedAt: &lastUsed,
	}
	testing_roundtrip.RequireFullyPopulated(t, *full)
	second := &webauthndomain.WebAuthnCredential{CredentialID: "bGlmZWN5Y2xlLTI", UserID: f.Owner, PublicKey: "a2V5LTI", Transports: []string{}, CreatedAt: f.Now}
	others := &webauthndomain.WebAuthnCredential{CredentialID: "bGlmZWN5Y2xlLTM", UserID: f.Other, PublicKey: "a2V5LTM", Transports: []string{}, CreatedAt: f.Now}
	for _, credential := range []*webauthndomain.WebAuthnCredential{full, second, others} {
		if err := f.Repo.Create(ctx, credential); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}
	got, err := f.Repo.FindByCredentialID(ctx, full.CredentialID)
	if err != nil || got == nil {
		t.Fatalf("FindByCredentialID = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *full, *got)
	testing_invariants.RequireRejected(t, *full, func(c *webauthndomain.WebAuthnCredential) error { return f.Repo.Create(ctx, c) }, func() (*webauthndomain.WebAuthnCredential, error) {
		return f.Repo.FindByCredentialID(ctx, full.CredentialID)
	})
	recreated := *full
	recreated.SignCount = 0
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(c *webauthndomain.WebAuthnCredential) error { return f.Repo.Create(ctx, c) }, func() (*webauthndomain.WebAuthnCredential, error) {
		return f.Repo.FindByCredentialID(ctx, full.CredentialID)
	})

	used := f.Now.Add(time.Minute)
	if err := f.Repo.UpdateSignCount(ctx, full.CredentialID, 9, used); err != nil {
		t.Fatalf("UpdateSignCount: %v", err)
	}
	if got, err := f.Repo.FindByCredentialID(ctx, full.CredentialID); err != nil || got == nil || got.SignCount != 9 || got.LastUsedAt == nil || !got.LastUsedAt.Equal(used) {
		t.Fatalf("署名の回数を記録した資格情報 = (%+v, %v)", got, err)
	}

	if err := f.Repo.Delete(ctx, f.Other, full.CredentialID); err != nil {
		t.Fatalf("ほかの利用者の Delete: %v", err)
	}
	if got, err := f.Repo.FindByCredentialID(ctx, full.CredentialID); err != nil || got == nil {
		t.Fatalf("ほかの利用者の Delete の後の資格情報 = (%+v, %v)、残るはず", got, err)
	}
	if err := f.Repo.Delete(ctx, f.Owner, full.CredentialID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got, err := f.Repo.FindByCredentialID(ctx, full.CredentialID); err != nil || got != nil {
		t.Fatalf("削除した資格情報 = (%+v, %v)", got, err)
	}
	if err := f.Repo.DeleteAllForSub(ctx, f.Owner); err != nil {
		t.Fatalf("DeleteAllForSub: %v", err)
	}
	if listed, err := f.Repo.ListBySub(ctx, f.Owner); err != nil || len(listed) != 0 {
		t.Fatalf("DeleteAllForSub の後の資格情報 = (%+v, %v)", listed, err)
	}
	if listed, err := f.Repo.ListBySub(ctx, f.Other); err != nil || len(listed) != 1 {
		t.Fatalf("ほかの利用者の資格情報 = (%+v, %v)、残るはず", listed, err)
	}
}
