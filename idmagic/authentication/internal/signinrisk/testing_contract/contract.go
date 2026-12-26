// Package testing_contract は、見慣れたサインインの性質とリスクのあるサインインの保存の共有契約である。
// メモリと PostgreSQL のアダプターが同じ契約を満たす。
package testing_contract

import (
	"context"
	"fmt"
	"testing"
	"time"

	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
)

// Fixture は一つのテナントと、そのテナントの二人の User を持つ。
type Fixture struct {
	Repository    signinriskports.Repository
	TenantID      string
	OtherTenantID string
	UserID        string
	OtherUserID   string
	Now           time.Time
}

func Run(t *testing.T, newFixture func(*testing.T) Fixture) {
	t.Helper()
	for _, c := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"記録と照合", runRememberAndLookup},
		{"保持期間より古い性質", runIgnoresIdleProperties},
		{"利用者とテナントの境界", runScopesToUserAndTenant},
		{"種類ごとの上限", runKeepsTheNewestPerKind},
		{"掃除", runDeleteIdleBefore},
		{"国と ASN の照合", runCountryAndASN},
		{"直前の位置", runKeepsTheLastLocation},
		{"直前の位置の消去", runDeletesLocations},
		{"リスクのあるサインインの記録", runRecordsRiskySignIn},
		{"リスクのあるサインインの一覧", runPagesRiskySignIns},
		{"安全の確認", runReviewsSafe},
		{"侵害の確認", runReviewsCompromised},
		{"リスクのあるサインインの消去", runDeletesRiskySignIns},
	} {
		t.Run(c.name, func(t *testing.T) { c.check(t, newFixture(t)) })
	}
}

func remember(t *testing.T, f Fixture, userID string, at time.Time, properties ...signinriskports.FamiliarProperty) {
	t.Helper()
	if err := f.Repository.Remember(context.Background(), f.TenantID, userID, properties, at, 50); err != nil {
		t.Fatalf("Remember: %v", err)
	}
}

func familiarity(t *testing.T, f Fixture, tenantID, userID, device, network string, since time.Time) signinriskports.Familiarity {
	t.Helper()
	got, err := f.Repository.Familiarity(context.Background(), tenantID, userID,
		signinriskports.PropertyHashes{Device: device, Network: network}, since)
	if err != nil {
		t.Fatalf("Familiarity: %v", err)
	}
	return got
}

func device(hash string) signinriskports.FamiliarProperty {
	return signinriskports.FamiliarProperty{Kind: signinriskports.PropertyDevice, ValueHash: hash}
}

func network(hash string) signinriskports.FamiliarProperty {
	return signinriskports.FamiliarProperty{Kind: signinriskports.PropertyNetwork, ValueHash: hash}
}

//spec:covers REQ-AUTHENTICATION-046: 記録した端末とネットワークを見慣れたものとして照合し、記録のない User を学習の対象として返す。
func runRememberAndLookup(t *testing.T, f Fixture) {
	t.Helper()
	since := f.Now.Add(-time.Hour)
	if got := familiarity(t, f, f.TenantID, f.UserID, "d1", "n1", since); got != (signinriskports.Familiarity{}) {
		t.Fatalf("before remember = %+v, want no history", got)
	}
	remember(t, f, f.UserID, f.Now, device("d1"), network("n1"))
	remember(t, f, f.UserID, f.Now, device("d1"), network("n1")) // 重複した記録は一件になる。
	if got := familiarity(t, f, f.TenantID, f.UserID, "d1", "n1", since); got != (signinriskports.Familiarity{HasHistory: true, DeviceFamiliar: true, NetworkFamiliar: true}) {
		t.Fatalf("familiar = %+v", got)
	}
	if got := familiarity(t, f, f.TenantID, f.UserID, "d2", "n2", since); got != (signinriskports.Familiarity{HasHistory: true}) {
		t.Fatalf("unfamiliar = %+v", got)
	}
	// 種類をまたいで一致させない。
	if got := familiarity(t, f, f.TenantID, f.UserID, "n1", "d1", since); got != (signinriskports.Familiarity{HasHistory: true}) {
		t.Fatalf("crossed kinds = %+v", got)
	}
	// 空のハッシュ (Cookie のない要求) は見慣れない。
	if got := familiarity(t, f, f.TenantID, f.UserID, "", "n1", since); got.DeviceFamiliar {
		t.Fatalf("empty device hash = %+v", got)
	}
}

//spec:covers REQ-AUTHENTICATION-046: 最後のサインインの完了から保持期間を過ぎた性質は、掃除の前でも見慣れたものとしない。
func runIgnoresIdleProperties(t *testing.T, f Fixture) {
	t.Helper()
	remember(t, f, f.UserID, f.Now.Add(-91*24*time.Hour), device("old"), network("old-n"))
	since := f.Now.Add(-90 * 24 * time.Hour)
	if got := familiarity(t, f, f.TenantID, f.UserID, "old", "old-n", since); got != (signinriskports.Familiarity{}) {
		t.Fatalf("idle = %+v, want no history", got)
	}
	// 境界の時刻に使われた性質は保持期間の中にある。
	remember(t, f, f.UserID, since, device("edge"))
	if got := familiarity(t, f, f.TenantID, f.UserID, "edge", "", since); !got.DeviceFamiliar {
		t.Fatalf("edge = %+v, want familiar", got)
	}
}

func runScopesToUserAndTenant(t *testing.T, f Fixture) {
	t.Helper()
	since := f.Now.Add(-time.Hour)
	remember(t, f, f.UserID, f.Now, device("d1"), network("n1"))
	if got := familiarity(t, f, f.TenantID, f.OtherUserID, "d1", "n1", since); got != (signinriskports.Familiarity{}) {
		t.Fatalf("other user = %+v", got)
	}
	if got := familiarity(t, f, f.OtherTenantID, f.UserID, "d1", "n1", since); got != (signinriskports.Familiarity{}) {
		t.Fatalf("other tenant = %+v", got)
	}
}

func runKeepsTheNewestPerKind(t *testing.T, f Fixture) {
	t.Helper()
	since := f.Now.Add(-time.Hour)
	for i := range 3 {
		if err := f.Repository.Remember(context.Background(), f.TenantID, f.UserID,
			[]signinriskports.FamiliarProperty{device(fmt.Sprintf("d%d", i)), network(fmt.Sprintf("n%d", i))},
			f.Now.Add(time.Duration(i)*time.Minute-time.Hour+time.Minute), 2); err != nil {
			t.Fatalf("Remember: %v", err)
		}
	}
	if got := familiarity(t, f, f.TenantID, f.UserID, "d0", "n0", since); got.DeviceFamiliar || got.NetworkFamiliar {
		t.Fatalf("oldest = %+v, want trimmed", got)
	}
	if got := familiarity(t, f, f.TenantID, f.UserID, "d2", "n1", since); !got.DeviceFamiliar || !got.NetworkFamiliar {
		t.Fatalf("newest = %+v, want kept", got)
	}
}

func runDeleteIdleBefore(t *testing.T, f Fixture) {
	t.Helper()
	remember(t, f, f.UserID, f.Now.Add(-2*time.Hour), device("old"))
	remember(t, f, f.UserID, f.Now, device("new"))
	deleted, err := f.Repository.DeleteIdleBefore(context.Background(), f.Now.Add(-time.Hour))
	// 掃除はテナントをまたぐので、共有の DB ではほかのテストの行も消えうる。件数は下限だけを確かめる。
	if err != nil || deleted < 1 {
		t.Fatalf("DeleteIdleBefore = (%d, %v), want at least 1", deleted, err)
	}
	since := f.Now.Add(-3 * time.Hour)
	if got := familiarity(t, f, f.TenantID, f.UserID, "old", "", since); got.DeviceFamiliar {
		t.Fatalf("deleted property is still familiar: %+v", got)
	}
	if got := familiarity(t, f, f.TenantID, f.UserID, "new", "", since); !got.DeviceFamiliar {
		t.Fatalf("kept property = %+v", got)
	}
}
