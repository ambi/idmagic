package testing_contract

import (
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	directorydomain "github.com/ambi/idmagic/backend/sourcing/internal/directory/domain"
	directoryinternalports "github.com/ambi/idmagic/backend/sourcing/internal/directory/ports"
)

type PasswordFixture struct {
	Store                                                  directoryinternalports.PasswordChallengeStore
	TenantID, OtherTenantID, ConnectorID, OtherConnectorID string
}

// RunPasswordChallenges は SQL とメモリで同じ配送、単回性と期限を観測する。
func RunPasswordChallenges(t *testing.T, f PasswordFixture) {
	t.Helper()
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Microsecond)
	makeItem := func() directorydomain.PasswordChallenge {
		return directorydomain.PasswordChallenge{ID: uuid.NewV4().String(), TenantID: f.TenantID, ConnectorID: f.ConnectorID, Revision: 7, KeyID: "encryption-key", ExpiresAt: now.Add(5 * time.Second), EncryptedRequest: "encrypted-only"}
	}
	item := makeItem()
	if err := f.Store.Enqueue(ctx, item, now); err != nil {
		t.Fatal(err)
	}
	for _, attempt := range []struct {
		tenant, connector string
		revision          int64
	}{{f.OtherTenantID, f.ConnectorID, 7}, {f.TenantID, f.OtherConnectorID, 7}, {f.TenantID, f.ConnectorID, 8}} {
		got, err := f.Store.Claim(ctx, attempt.tenant, attempt.connector, attempt.revision, now)
		if err != nil || got != nil {
			t.Fatalf("invalid claim: %+v %v", got, err)
		}
	}
	if err := f.Store.Complete(ctx, f.TenantID, f.ConnectorID, item.ID, 7, directorydomain.PasswordAccepted, now); !errors.Is(err, directoryinternalports.ErrDelegationUnavailable) {
		t.Fatalf("unclaimed completion: %v", err)
	}
	var wg sync.WaitGroup
	claimed := make(chan *directorydomain.PasswordChallenge, 8)
	for range 8 {
		wg.Go(func() {
			got, err := f.Store.Claim(ctx, f.TenantID, f.ConnectorID, 7, now)
			if err != nil {
				t.Error(err)
			}
			if got != nil {
				claimed <- got
			}
		})
	}
	wg.Wait()
	close(claimed)
	if len(claimed) != 1 {
		t.Fatalf("claim count = %d", len(claimed))
	}
	got := <-claimed
	if got.ID != item.ID || got.EncryptedRequest != "encrypted-only" {
		t.Fatalf("claim = %+v", got)
	}
	stored, err := f.Store.Find(ctx, f.TenantID, item.ID)
	if err != nil || stored == nil || !stored.Delivered || stored.EncryptedRequest != "" {
		t.Fatalf("ciphertext retained: %+v %v", stored, err)
	}
	for _, r := range []struct {
		tenant, connector string
		revision          int64
		result            directorydomain.PasswordResult
		at                time.Time
	}{
		{f.OtherTenantID, f.ConnectorID, 7, directorydomain.PasswordAccepted, now},
		{f.TenantID, f.OtherConnectorID, 7, directorydomain.PasswordAccepted, now},
		{f.TenantID, f.ConnectorID, 8, directorydomain.PasswordAccepted, now},
		{f.TenantID, f.ConnectorID, 7, "unknown", now},
		{f.TenantID, f.ConnectorID, 7, directorydomain.PasswordAccepted, item.ExpiresAt},
		{f.TenantID, f.ConnectorID, 7, directorydomain.PasswordAccepted, item.ExpiresAt.Add(time.Microsecond)},
	} {
		if err := f.Store.Complete(ctx, r.tenant, r.connector, item.ID, r.revision, r.result, r.at); !errors.Is(err, directoryinternalports.ErrDelegationUnavailable) {
			t.Fatalf("invalid completion %+v: %v", r, err)
		}
	}
	for range 2 {
		if err := f.Store.Complete(ctx, f.TenantID, f.ConnectorID, item.ID, 7, directorydomain.PasswordAccepted, item.ExpiresAt.Add(-time.Microsecond)); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Store.Complete(ctx, f.TenantID, f.ConnectorID, item.ID, 7, directorydomain.PasswordInvalid, now); !errors.Is(err, directoryinternalports.ErrDelegationUnavailable) {
		t.Fatalf("conflicting completion: %v", err)
	}
	if err := f.Store.Sweep(ctx, item.ExpiresAt); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Store.Find(ctx, f.TenantID, item.ID); err != nil || got != nil {
		t.Fatalf("expired item: %+v %v", got, err)
	}
	checkPasswordChallengeDeletion(t, f, makeItem(), now)
	for range directorydomain.MaxPasswordChallenges {
		if err := f.Store.Enqueue(ctx, makeItem(), now); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Store.Enqueue(ctx, makeItem(), now); !errors.Is(err, directoryinternalports.ErrDelegationUnavailable) {
		t.Fatalf("queue limit: %v", err)
	}
}

// 委譲の呼び出し側は結果を返すときに要求を片付け、待ち行列の枠を空ける。
//
//spec:covers REQ-SOURCING-026: 要求を削除すると再配送されず、別テナントの削除は要求に届かない。
func checkPasswordChallengeDeletion(t *testing.T, f PasswordFixture, item directorydomain.PasswordChallenge, now time.Time) {
	t.Helper()
	ctx := t.Context()
	if err := f.Store.Enqueue(ctx, item, now); err != nil {
		t.Fatal(err)
	}
	if err := f.Store.Delete(ctx, f.OtherTenantID, item.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Store.Find(ctx, f.TenantID, item.ID); err != nil || got == nil {
		t.Fatalf("Find after foreign Delete = (%+v, %v), want the queued challenge", got, err)
	}
	for range 2 {
		if err := f.Store.Delete(ctx, f.TenantID, item.ID); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := f.Store.Claim(ctx, f.TenantID, f.ConnectorID, item.Revision, now); err != nil || got != nil {
		t.Fatalf("Claim after Delete = (%+v, %v), want no challenge", got, err)
	}
}
