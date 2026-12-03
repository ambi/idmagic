package testing_contract

import (
	"context"
	"testing"
	"time"

	tokenports "github.com/ambi/idmagic/backend/oauth2/internal/token/ports"
)

type DenylistFixture struct {
	Denylist tokenports.AccessTokenDenylist
	Context  context.Context
	Now      time.Time
}

type NewDenylistFixture func(t *testing.T) DenylistFixture

// RunDenylist は、失効したアクセストークンの jti が、トークンの期限まで失効として読めることを確かめる。
// 保護リソースと UserInfo は、IsRevoked が true なら invalid_token で拒否する。
//
//spec:covers REQ-OAUTH2-047: 失効のリストに加えた jti は期限の前まで失効と読め、期限ちょうどから後と、加えていない jti は失効と読めないこと。
func RunDenylist(t *testing.T, newFixture NewDenylistFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := f.Context
	jti, expired := "contract-jti-"+newUUID(t), "contract-jti-"+newUUID(t)
	if revoked, err := f.Denylist.IsRevoked(ctx, jti, f.Now); err != nil || revoked {
		t.Fatalf("IsRevoked before Add = (%v, %v)", revoked, err)
	}
	expiresAt := f.Now.Add(time.Hour)
	if err := f.Denylist.Add(ctx, jti, expiresAt); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if revoked, err := f.Denylist.IsRevoked(ctx, jti, expiresAt.Add(-time.Microsecond)); err != nil || !revoked {
		t.Fatalf("期限の直前の IsRevoked = (%v, %v)、true のはず", revoked, err)
	}
	if revoked, err := f.Denylist.IsRevoked(ctx, jti, expiresAt); err != nil || revoked {
		t.Fatalf("期限ちょうどの IsRevoked = (%v, %v)、false のはず", revoked, err)
	}
	if err := f.Denylist.Add(ctx, expired, f.Now.Add(-time.Second)); err != nil {
		t.Fatalf("Add expired: %v", err)
	}
	if revoked, err := f.Denylist.IsRevoked(ctx, expired, f.Now); err != nil || revoked {
		t.Fatalf("期限を過ぎた jti の IsRevoked = (%v, %v)、false のはず", revoked, err)
	}
}
