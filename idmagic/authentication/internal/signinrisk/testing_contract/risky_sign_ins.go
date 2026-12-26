package testing_contract

import (
	"context"
	"slices"
	"testing"
	"time"

	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func newID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func record(t *testing.T, f Fixture, userID string, at time.Time, device, network string) signinriskports.RiskySignIn {
	t.Helper()
	signIn := signinriskports.RiskySignIn{
		ID: newID(t), TenantID: f.TenantID, UserID: userID, SessionID: newID(t), DetectedAt: at,
		RiskLevel: "medium", RiskSignals: []string{"unfamiliar_device", "unfamiliar_network"},
		IP: "198.51.100.7", UserAgent: "UA",
		Hashes: signinriskports.PropertyHashes{Device: device, Network: network}, State: signinriskports.Unreviewed,
	}
	if err := f.Repository.Record(context.Background(), signIn); err != nil {
		t.Fatalf("Record: %v", err)
	}
	return signIn
}

func find(t *testing.T, f Fixture, tenantID, id string) *signinriskports.RiskySignIn {
	t.Helper()
	got, err := f.Repository.Find(context.Background(), tenantID, id)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	return got
}

func review(t *testing.T, f Fixture, id string, state signinriskports.ReviewState, at time.Time) (*signinriskports.RiskySignIn, bool) {
	t.Helper()
	got, changed, err := f.Repository.Review(context.Background(), signinriskports.Review{
		TenantID: f.TenantID, ID: id, State: state, ReviewerID: f.OtherUserID, At: at, PropertyLimit: 2,
	})
	if err != nil {
		t.Fatalf("Review: %v", err)
	}
	return got, changed
}

func ids(signIns []signinriskports.RiskySignIn) []string {
	out := make([]string, len(signIns))
	for i, signIn := range signIns {
		out[i] = signIn.ID
	}
	return out
}

//spec:covers REQ-AUTHENTICATION-047: 記録した値をそのまま読み出し、別のテナントと存在しない ID では見つからない。
func runRecordsRiskySignIn(t *testing.T, f Fixture) {
	t.Helper()
	want := record(t, f, f.UserID, f.Now, "d1", "")
	got := find(t, f, f.TenantID, want.ID)
	if got == nil || !got.DetectedAt.Equal(want.DetectedAt) || !slices.Equal(got.RiskSignals, want.RiskSignals) {
		t.Fatalf("found = %+v, want %+v", got, want)
	}
	if got.UserID != want.UserID || got.SessionID != want.SessionID || got.RiskLevel != want.RiskLevel || got.IP != want.IP ||
		got.UserAgent != want.UserAgent || got.Hashes != want.Hashes ||
		got.State != signinriskports.Unreviewed || got.ReviewedByUserID != "" || got.ReviewedAt != nil {
		t.Fatalf("found = %+v, want %+v", got, want)
	}
	for name, missing := range map[string]*signinriskports.RiskySignIn{
		"other tenant": find(t, f, f.OtherTenantID, want.ID),
		"unknown id":   find(t, f, f.TenantID, newID(t)),
		"not a uuid":   find(t, f, f.TenantID, "not-a-uuid"),
	} {
		if missing != nil {
			t.Errorf("%s = %+v, want nil", name, missing)
		}
	}
}

//spec:covers REQ-AUTHENTICATION-048: 時刻と ID の降順で両方向にページングし、状態とテナントで絞り込む。
func runPagesRiskySignIns(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	oldest := record(t, f, f.UserID, f.Now.Add(-time.Hour), "d1", "n1")
	// 同じ時刻の二件は ID の降順に並ぶ。
	tied := []string{record(t, f, f.UserID, f.Now, "d2", "n2").ID, record(t, f, f.OtherUserID, f.Now, "d3", "n3").ID}
	slices.Sort(tied)
	want := []string{tied[1], tied[0], oldest.ID}
	filter := signinriskports.RiskySignInFilter{TenantID: f.TenantID}
	at := func(i int) *signinriskports.RiskySignInPosition {
		signIn := find(t, f, f.TenantID, want[i])
		return &signinriskports.RiskySignInPosition{DetectedAt: signIn.DetectedAt, ID: signIn.ID}
	}
	type list func(context.Context, signinriskports.RiskySignInFilter, *signinriskports.RiskySignInPosition, int) ([]signinriskports.RiskySignIn, error)
	for _, c := range []struct {
		name     string
		list     list
		position *signinriskports.RiskySignInPosition
		limit    int
		want     []string
	}{
		{"先頭から", f.Repository.ListPage, nil, 2, want[:2]},
		{"同じ時刻の一件目の後ろ", f.Repository.ListPage, at(0), 5, want[1:]},
		{"末尾の後ろ", f.Repository.ListPage, at(2), 5, []string{}},
		{"末尾から", f.Repository.ListPageBefore, nil, 2, want[1:]},
		{"三件目の直前", f.Repository.ListPageBefore, at(2), 1, want[1:2]},
		{"先頭の前", f.Repository.ListPageBefore, at(0), 5, []string{}},
	} {
		got, err := c.list(ctx, filter, c.position, c.limit)
		if err != nil || !slices.Equal(ids(got), c.want) {
			t.Errorf("%s = %v, %v, want %v", c.name, ids(got), err, c.want)
		}
	}

	review(t, f, oldest.ID, signinriskports.ConfirmedSafe, f.Now)
	for _, c := range []struct {
		filter signinriskports.RiskySignInFilter
		want   []string
	}{
		{filter, want},
		{signinriskports.RiskySignInFilter{TenantID: f.TenantID, State: signinriskports.Unreviewed}, want[:2]},
		{signinriskports.RiskySignInFilter{TenantID: f.TenantID, State: signinriskports.ConfirmedSafe}, want[2:]},
		{signinriskports.RiskySignInFilter{TenantID: f.OtherTenantID}, []string{}},
	} {
		forward, err := f.Repository.ListPage(ctx, c.filter, nil, 10)
		if err != nil || !slices.Equal(ids(forward), c.want) {
			t.Errorf("%+v = %v, %v, want %v", c.filter, ids(forward), err, c.want)
		}
		backward, err := f.Repository.ListPageBefore(ctx, c.filter, nil, 10)
		if err != nil || !slices.Equal(ids(backward), c.want) {
			t.Errorf("%+v backward = %v, %v, want %v", c.filter, ids(backward), err, c.want)
		}
		if count, err := f.Repository.Count(ctx, c.filter); err != nil || count != int64(len(c.want)) {
			t.Errorf("%+v count = %d, %v, want %d", c.filter, count, err, len(c.want))
		}
	}
}

//spec:covers REQ-AUTHENTICATION-049: 安全の確認は状態と見慣れた性質を一緒に変え、上限を守り、再び確認しても何も変えない。
func runReviewsSafe(t *testing.T, f Fixture) {
	t.Helper()
	since := f.Now.Add(-time.Hour)
	remember(t, f, f.UserID, f.Now.Add(-2*time.Minute), device("old1"))
	remember(t, f, f.UserID, f.Now.Add(-time.Minute), device("old2"))
	signIn := record(t, f, f.UserID, f.Now.Add(-24*time.Hour), "d1", "n1")
	got, changed := review(t, f, signIn.ID, signinriskports.ConfirmedSafe, f.Now)
	if !changed || got.State != signinriskports.ConfirmedSafe || got.ReviewedByUserID != f.OtherUserID || got.ReviewedAt == nil || !got.ReviewedAt.Equal(f.Now) {
		t.Fatalf("review = %+v, %t", got, changed)
	}
	if got := familiarity(t, f, f.TenantID, f.UserID, "d1", "n1", since); !got.DeviceFamiliar || !got.NetworkFamiliar {
		t.Fatalf("familiarity = %+v, want both familiar as of the review", got)
	}
	if got := familiarity(t, f, f.TenantID, f.UserID, "old1", "", since); got.DeviceFamiliar {
		t.Fatal("the oldest device must be trimmed at the limit")
	}
	if got, changed := review(t, f, signIn.ID, signinriskports.ConfirmedSafe, f.Now.Add(time.Minute)); changed || !got.ReviewedAt.Equal(f.Now) {
		t.Fatalf("second review = %+v, %t, want no change", got, changed)
	}
	// 得られなかった性質は、空の値として見慣れたものにしない。
	bare := record(t, f, f.OtherUserID, f.Now, "", "")
	review(t, f, bare.ID, signinriskports.ConfirmedSafe, f.Now)
	if got := familiarity(t, f, f.TenantID, f.OtherUserID, "", "", since); got != (signinriskports.Familiarity{}) {
		t.Fatalf("empty properties = %+v, want none", got)
	}
	if got, changed := review(t, f, newID(t), signinriskports.ConfirmedSafe, f.Now); got != nil || changed {
		t.Fatalf("unknown id = %+v, %t, want nil", got, changed)
	}
}

//spec:covers REQ-AUTHENTICATION-050: 侵害の確認はそのサインインの性質だけを消し、安全の確認を覆せる。
func runReviewsCompromised(t *testing.T, f Fixture) {
	t.Helper()
	since := f.Now.Add(-time.Hour)
	remember(t, f, f.UserID, f.Now, device("home"), network("home-n"))
	remember(t, f, f.OtherUserID, f.Now, device("d1"), network("n1"))
	signIn := record(t, f, f.UserID, f.Now, "d1", "n1")
	review(t, f, signIn.ID, signinriskports.ConfirmedSafe, f.Now)
	if got, changed := review(t, f, signIn.ID, signinriskports.ConfirmedCompromised, f.Now); !changed || got.State != signinriskports.ConfirmedCompromised {
		t.Fatalf("review = %+v, %t", got, changed)
	}
	if got := familiarity(t, f, f.TenantID, f.UserID, "d1", "n1", since); got.DeviceFamiliar || got.NetworkFamiliar {
		t.Fatalf("suspect properties = %+v, want forgotten", got)
	}
	if got := familiarity(t, f, f.TenantID, f.UserID, "home", "home-n", since); !got.DeviceFamiliar || !got.NetworkFamiliar {
		t.Fatalf("own properties = %+v, want kept", got)
	}
	if got := familiarity(t, f, f.TenantID, f.OtherUserID, "d1", "n1", since); !got.DeviceFamiliar || !got.NetworkFamiliar {
		t.Fatalf("other user's properties = %+v, want kept", got)
	}
}

//spec:covers REQ-AUTHENTICATION-047: 期限を過ぎた記録と、完全削除した User の記録だけを消す。
func runDeletesRiskySignIns(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	expired := record(t, f, f.UserID, f.Now.Add(-91*24*time.Hour), "d1", "n1")
	reviewed := record(t, f, f.UserID, f.Now.Add(-91*24*time.Hour), "d1", "n1")
	review(t, f, reviewed.ID, signinriskports.ConfirmedSafe, f.Now)
	kept := record(t, f, f.UserID, f.Now, "d1", "n1")
	other := record(t, f, f.OtherUserID, f.Now, "d1", "n1")
	if deleted, err := f.Repository.DeleteDetectedBefore(ctx, f.Now.Add(-90*24*time.Hour)); err != nil || deleted < 2 {
		t.Fatalf("DeleteDetectedBefore = %d, %v, want at least 2", deleted, err)
	}
	if find(t, f, f.TenantID, expired.ID) != nil || find(t, f, f.TenantID, reviewed.ID) != nil || find(t, f, f.TenantID, kept.ID) == nil {
		t.Fatal("the sweep must delete only expired records, reviewed or not")
	}
	if err := f.Repository.DeleteAllForSub(ctx, f.UserID); err != nil {
		t.Fatal(err)
	}
	if find(t, f, f.TenantID, kept.ID) != nil || find(t, f, f.TenantID, other.ID) == nil {
		t.Fatal("erasing a user must delete only that user's records")
	}
}
