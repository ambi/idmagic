package testing_contract

import (
	"context"
	"testing"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
)

func location(latitude float64, at time.Time) authdomain.SignInLocation {
	return authdomain.SignInLocation{Latitude: latitude, Longitude: -139.7, AccuracyRadiusKm: 20, At: at}
}

func rememberLocation(t *testing.T, f Fixture, userID string, location authdomain.SignInLocation) {
	t.Helper()
	if err := f.Repository.RememberLocation(context.Background(), f.TenantID, userID, location); err != nil {
		t.Fatalf("RememberLocation: %v", err)
	}
}

// wantLocation は、since より後の直前の位置が want であることを確かめる。want が nil なら、ないことを確かめる。
func wantLocation(t *testing.T, f Fixture, tenantID, userID string, since time.Time, want *authdomain.SignInLocation) {
	t.Helper()
	got, err := f.Repository.LastLocation(context.Background(), tenantID, userID, since)
	if err != nil {
		t.Fatalf("LastLocation: %v", err)
	}
	if (got == nil) != (want == nil) || got != nil && (got.GeoLocation != want.GeoLocation || !got.At.Equal(want.At)) {
		t.Fatalf("location = %+v, want %+v", got, want)
	}
}

//spec:covers REQ-AUTHENTICATION-046: 国と ASN は種類ごとに履歴の有無と一致を返し、端末とネットワークだけの User では履歴なしとする。
//spec:covers REQ-AUTHENTICATION-050: 侵害の確認は、そのサインインの国と ASN だけを見慣れた性質から消す。
func runCountryAndASN(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	since := f.Now.Add(-time.Hour)
	lookup := func(country, asn string) signinriskports.Familiarity {
		t.Helper()
		got, err := f.Repository.Familiarity(ctx, f.TenantID, f.UserID, signinriskports.PropertyHashes{Country: country, ASN: asn}, since)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	remember(t, f, f.UserID, f.Now, device("d1"), network("n1"))
	if got := lookup("c1", "a1"); got != (signinriskports.Familiarity{HasHistory: true}) {
		t.Fatalf("without country history = %+v", got)
	}
	remember(t, f, f.UserID, f.Now, signinriskports.PropertyHashes{Country: "c1", ASN: "a1"}.Properties()...)
	if got := lookup("c1", "a2"); got != (signinriskports.Familiarity{
		HasHistory: true, HasCountryHistory: true, CountryFamiliar: true, HasASNHistory: true,
	}) {
		t.Fatalf("familiar country, unfamiliar ASN = %+v", got)
	}
	if got := lookup("a1", "a1"); got.CountryFamiliar || !got.ASNFamiliar {
		t.Fatalf("crossed kinds = %+v", got)
	}

	hashes := signinriskports.PropertyHashes{Country: "c2", ASN: "a2"}
	signIn := signinriskports.RiskySignIn{
		ID: newID(t), TenantID: f.TenantID, UserID: f.UserID, SessionID: newID(t), DetectedAt: f.Now, RiskLevel: "low",
		RiskSignals: []string{"unfamiliar_country"}, CountryCode: "BR", Hashes: hashes, State: signinriskports.Unreviewed,
	}
	if err := f.Repository.Record(ctx, signIn); err != nil {
		t.Fatal(err)
	}
	if got := find(t, f, f.TenantID, signIn.ID); got.CountryCode != "BR" || got.Hashes != hashes {
		t.Fatalf("record = %+v, want the country and the hashes", got)
	}
	review(t, f, signIn.ID, signinriskports.ConfirmedSafe, f.Now)
	if got := lookup("c2", "a2"); !got.CountryFamiliar || !got.ASNFamiliar {
		t.Fatalf("after confirming safe = %+v", got)
	}
	review(t, f, signIn.ID, signinriskports.ConfirmedCompromised, f.Now)
	if got := lookup("c2", "a2"); got.CountryFamiliar || got.ASNFamiliar {
		t.Fatalf("after confirming compromised = %+v", got)
	}
	if got := lookup("c1", "a1"); !got.CountryFamiliar || !got.ASNFamiliar {
		t.Fatalf("own country and ASN = %+v, want kept", got)
	}
}

//spec:covers REQ-AUTHENTICATION-057: 直前の位置は User ごとに一件で、新しいサインインだけが上書きし、保持期間より古い位置を返さない。
func runKeepsTheLastLocation(t *testing.T, f Fixture) {
	t.Helper()
	since := f.Now.Add(-time.Hour)
	wantLocation(t, f, f.TenantID, f.UserID, since, nil)
	latest := location(35.7, f.Now)
	rememberLocation(t, f, f.UserID, location(10, f.Now.Add(-time.Minute)))
	rememberLocation(t, f, f.UserID, latest)
	rememberLocation(t, f, f.UserID, location(20, f.Now.Add(-time.Second)))
	wantLocation(t, f, f.TenantID, f.UserID, since, &latest)
	wantLocation(t, f, f.TenantID, f.UserID, f.Now, &latest)
	wantLocation(t, f, f.TenantID, f.UserID, f.Now.Add(time.Second), nil)
	wantLocation(t, f, f.TenantID, f.OtherUserID, since, nil)
	wantLocation(t, f, f.OtherTenantID, f.UserID, since, nil)
}

//spec:covers REQ-AUTHENTICATION-057: 直前の位置は、期限を過ぎたときと、User の完全削除で消える。
//spec:covers REQ-AUTHENTICATION-050: 侵害の確認は User の直前の位置を消し、安全の確認とほかの User の位置は変えない。
func runDeletesLocations(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	epoch := time.Time{}
	own, other := location(35.7, f.Now), location(-10, f.Now)
	rememberLocation(t, f, f.UserID, own)
	rememberLocation(t, f, f.OtherUserID, other)
	signIn := record(t, f, f.UserID, f.Now, "d1", "n1")
	review(t, f, signIn.ID, signinriskports.ConfirmedSafe, f.Now)
	wantLocation(t, f, f.TenantID, f.UserID, epoch, &own)
	review(t, f, signIn.ID, signinriskports.ConfirmedCompromised, f.Now)
	wantLocation(t, f, f.TenantID, f.UserID, epoch, nil)
	wantLocation(t, f, f.TenantID, f.OtherUserID, epoch, &other)

	rememberLocation(t, f, f.UserID, location(35.7, f.Now.Add(-91*24*time.Hour)))
	if deleted, err := f.Repository.DeleteIdleBefore(ctx, f.Now.Add(-90*24*time.Hour)); err != nil || deleted < 1 {
		t.Fatalf("DeleteIdleBefore = %d, %v", deleted, err)
	}
	wantLocation(t, f, f.TenantID, f.UserID, epoch, nil)
	wantLocation(t, f, f.TenantID, f.OtherUserID, epoch, &other)

	rememberLocation(t, f, f.UserID, own)
	if err := f.Repository.DeleteAllForSub(ctx, f.OtherUserID); err != nil {
		t.Fatal(err)
	}
	wantLocation(t, f, f.TenantID, f.OtherUserID, epoch, nil)
	wantLocation(t, f, f.TenantID, f.UserID, epoch, &own)
}
