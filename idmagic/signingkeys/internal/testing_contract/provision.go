package testing_contract

import (
	"errors"
	"testing"
	"time"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
)

// RunProvision は、読み取りの経路が鍵を作らず、作成の操作だけが鍵の集合を始めることを検査する。
//
//spec:covers REQ-SIGNINGKEYS-016: 作成していない集合では署名のための取得が ErrNoActiveKey で失敗し、公開鍵にも一覧にも鍵が現れず、作成は何度呼んでも同じ Active の鍵を返すこと。
func RunProvision(t *testing.T, newFixture func(*testing.T) Fixture) {
	t.Helper()
	f := newFixture(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	for _, usage := range []signingdomain.KeyUsage{
		signingdomain.KeyUsageSigning, signingdomain.KeyUsageOIDCSigning,
		signingdomain.KeyUsageIdJagSigning, signingdomain.KeyUsageSsfSigning, signingdomain.KeyUsageXMLFederationSigning,
	} {
		ctx := signingports.WithKeyScope(signingports.WithKeyUsage(f.Context, usage), "provision-contract")
		if key, err := f.Store.GetActiveKey(ctx, now); !errors.Is(err, signingdomain.ErrNoActiveKey) || key != nil {
			t.Fatalf("%s: active key before provisioning = %+v err=%v, want ErrNoActiveKey", usage, key, err)
		}
		if keys, err := f.Store.ListPublicKeys(ctx, now); err != nil || len(keys) != 0 {
			t.Fatalf("%s: public keys before provisioning = %+v err=%v, want none", usage, keys, err)
		}
		if keys, err := f.Store.GetAllKeys(ctx); err != nil || len(keys) != 0 {
			t.Fatalf("%s: reads created keys = %+v err=%v", usage, keys, err)
		}
		first, err := f.Store.Provision(ctx, now)
		if err != nil || first == nil || !first.Active || first.Usage != usage {
			t.Fatalf("%s: provisioned key = %+v err=%v", usage, first, err)
		}
		again, err := f.Store.Provision(ctx, now.Add(time.Minute))
		if err != nil || again == nil || again.Kid != first.Kid {
			t.Fatalf("%s: second provisioning = %+v err=%v, want the same kid %q", usage, again, err, first.Kid)
		}
		active, err := f.Store.GetActiveKey(ctx, now)
		if err != nil || active.Kid != first.Kid {
			t.Fatalf("%s: active key after provisioning = %+v err=%v, want %q", usage, active, err, first.Kid)
		}
		if keys, err := f.Store.GetAllKeys(ctx); err != nil || len(keys) != 1 {
			t.Fatalf("%s: keys after provisioning twice = %+v err=%v, want one", usage, keys, err)
		}
	}
}
