package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	signinriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

// 東京とサンパウロはおよそ 18,500 km 離れている。
var (
	tokyo    = authdomain.IPIntelligence{CountryCode: "JP", ASN: 64500, Location: &authdomain.GeoLocation{Latitude: 35.6895, Longitude: 139.6917}}
	saoPaulo = authdomain.IPIntelligence{CountryCode: "BR", ASN: 64501, Location: &authdomain.GeoLocation{Latitude: -23.5505, Longitude: -46.6333}}
)

// from は、同じ端末と同じネットワークからの、IP の情報だけが違う試行である。
func from(intelligence authdomain.IPIntelligence) signinriskusecases.Attempt {
	a := attempt("device-a", "203.0.113.10")
	a.IP = intelligence
	return a
}

func assess(t *testing.T, deps signinriskusecases.Deps, a signinriskusecases.Attempt, at time.Time) authdomain.SignInRisk {
	t.Helper()
	risk, err := deps.Assess(context.Background(), a, at)
	if err != nil {
		t.Fatal(err)
	}
	return risk
}

//spec:covers REQ-AUTHENTICATION-046: データを設定した後の最初の完了までは国、ASN、移動の信号を出さず、その後は完了したサインインと比べる。
func TestAssessComparesTheOriginWithCompletedSignIns(t *testing.T) {
	ctx := context.Background()
	deps := signinriskusecases.Deps{Repo: newRepository(t)}
	deps.RememberCompletion(ctx, from(authdomain.IPIntelligence{}), now)
	if got := assess(t, deps, from(tokyo), now); got.Level != policydomain.SignInRiskNone {
		t.Fatalf("before learning the origin = %+v, want none", got)
	}
	deps.RememberCompletion(ctx, from(tokyo), now)
	if got := assess(t, deps, from(tokyo), now); got.Level != policydomain.SignInRiskNone {
		t.Fatalf("familiar origin = %+v, want none", got)
	}
	got := assess(t, deps, from(saoPaulo), now.Add(time.Hour))
	if got.Level != policydomain.SignInRiskMedium || !slices.Equal(got.Signals, []string{
		authdomain.SignalUnfamiliarCountry, authdomain.SignalUnfamiliarASN, authdomain.SignalImpossibleTravel,
	}) {
		t.Fatalf("an hour later from Sao Paulo = %+v", got)
	}
	if got := assess(t, deps, from(saoPaulo), now.Add(24*time.Hour)); got.Level != policydomain.SignInRiskLow {
		t.Fatalf("a day later = %+v, want low without the travel signal", got)
	}
}

//spec:covers REQ-AUTHENTICATION-046: 匿名の IP からの完了は、国、ASN、位置を学習しない。
//spec:covers REQ-AUTHENTICATION-057: 位置は丸めて保存し、匿名の IP からの完了は直前の位置を変えない。
func TestRememberCompletionKeepsOnlyTheUsersOwnOrigin(t *testing.T) {
	ctx := context.Background()
	repo := newRepository(t)
	deps := signinriskusecases.Deps{Repo: repo}
	deps.RememberCompletion(ctx, from(tokyo), now)
	proxied := saoPaulo
	proxied.Anonymous = true
	deps.RememberCompletion(ctx, from(proxied), now.Add(time.Hour))

	location, err := repo.LastLocation(ctx, tenantID, aliceID, time.Time{})
	if err != nil || location == nil || location.Latitude != 35.7 || location.Longitude != 139.7 || !location.At.Equal(now) {
		t.Fatalf("location = (%+v, %v), want the rounded location of the direct sign-in", location, err)
	}
	if got := assess(t, deps, from(saoPaulo), now.Add(72*time.Hour)); !slices.Equal(got.Signals, []string{
		authdomain.SignalUnfamiliarCountry, authdomain.SignalUnfamiliarASN,
	}) {
		t.Fatalf("after a proxied sign-in = %+v, want the exit's country and ASN still unfamiliar", got)
	}
}

type failingLocations struct{ signinriskports.Repository }

func (failingLocations) LastLocation(context.Context, string, string, time.Time) (*authdomain.SignInLocation, error) {
	return nil, errors.New("store down")
}

//spec:covers REQ-AUTHENTICATION-046: 直前の位置を読めない場合はエラーを返し、位置が要らないサインインには影響しない。
func TestAssessFailsWhenTheLastLocationIsUnavailable(t *testing.T) {
	deps := signinriskusecases.Deps{Repo: failingLocations{newRepository(t)}}
	if _, err := deps.Assess(context.Background(), from(tokyo), now); err == nil {
		t.Fatal("Assess must fail when the last location cannot be read")
	}
	assess(t, deps, from(authdomain.IPIntelligence{}), now)
}

//spec:covers REQ-AUTHENTICATION-056: リスクの検出のイベントは、匿名の IP でも国コードを持つ。
//spec:covers REQ-AUTHENTICATION-049: 安全の確認は、そのサインインの国と ASN を見慣れた性質にする。
func TestDetectedKeepsTheCountryForReview(t *testing.T) {
	ctx := context.Background()
	var events []spec.DomainEvent
	repo := newRepository(t)
	deps := signinriskusecases.Deps{Repo: repo, Emit: func(e spec.DomainEvent) { events = append(events, e) }}
	deps.RememberCompletion(ctx, from(tokyo), now)
	proxied := authdomain.IPIntelligence{CountryCode: "DE", ASN: 64502, Anonymous: true}
	deps.Detected(ctx, from(saoPaulo), pgstore.ID("s1"), assess(t, deps, from(saoPaulo), now), now)
	deps.Detected(ctx, from(proxied), pgstore.ID("s2"), assess(t, deps, from(proxied), now), now.Add(time.Second))

	countries := []string{}
	for _, event := range events {
		if detected, ok := event.(*authdomain.SignInRiskDetected); ok {
			countries = append(countries, detected.CountryCode)
		}
	}
	if !slices.Equal(countries, []string{"BR", "DE"}) {
		t.Fatalf("event countries = %v", countries)
	}
	signIns, err := repo.ListPage(ctx, signinriskports.RiskySignInFilter{TenantID: tenantID}, nil, 10)
	if err != nil || len(signIns) != 2 || signIns[0].CountryCode != "DE" || signIns[1].CountryCode != "BR" {
		t.Fatalf("records = (%+v, %v)", signIns, err)
	}
	if signIns[0].Hashes.Country != "" || signIns[0].Hashes.ASN != "" {
		t.Fatalf("hashes of the anonymous sign-in = %+v, want no country or ASN", signIns[0].Hashes)
	}
	if _, err := deps.ConfirmSafe(ctx, tenantID, signIns[1].ID, pgstore.ID("admin"), now); err != nil {
		t.Fatal(err)
	}
	if got := assess(t, deps, from(saoPaulo), now.Add(72*time.Hour)); got.Level != policydomain.SignInRiskNone {
		t.Fatalf("after confirming safe = %+v, want none", got)
	}
}
