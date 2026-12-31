// Package testing_contract defines the shared logout persistence contract.
// 約束ごとに関数を分け、頼るユースケースの判定と支える要件を各関数の注記に書く。
package testing_contract

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"

	logoutdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/domain"
	logoutports "github.com/ambi/idmagic/idmagic/oauth2/logout/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
)

// Fixture の Sid と OtherSid は TenantID のログインセッション、ClientID と OtherClientID は TenantID のクライアントである。
// アダプターが外部キーを持つなら、組み立て側が存在する主体を渡す。NewID は UUID を返す。
type Fixture struct {
	Sessions      logoutports.ClientSessionStore
	Notifications logoutports.LogoutNotificationStore
	TenantID      string
	OtherTenantID string
	Sid           string
	OtherSid      string
	ClientID      string
	OtherClientID string
	Now           time.Time
	NewID         func() string
}

type NewFixture func(t *testing.T) Fixture

// clientCleaner は、アプリケーションの削除がストアに求める操作である（oauth2.ApplicationDeletion）。
type clientCleaner interface {
	DeleteForClient(ctx context.Context, tenantID, clientID string) error
}

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"セッションの記録", sessionUpsert},
		{"セッションの絞り込み", sessionListBySid},
		{"クライアントの削除", sessionDeleteForClient},
		{"通知の往復", notificationRoundTrip},
		{"通知のテナント", notificationTenant},
		{"未投入の通知", notificationUndispatched},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

func upsert(t *testing.T, f Fixture, sid, clientID string, issuedAt time.Time) {
	t.Helper()
	if err := f.Sessions.Upsert(context.Background(), &logoutdomain.ClientSession{
		TenantID: f.TenantID, Sid: sid, ClientID: clientID, FirstIssuedAt: issuedAt, LastIssuedAt: issuedAt,
	}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
}

func listBySid(t *testing.T, f Fixture, tenantID, sid string) []*logoutdomain.ClientSession {
	t.Helper()
	got, err := f.Sessions.ListBySid(context.Background(), tenantID, sid)
	if err != nil {
		t.Fatalf("ListBySid: %v", err)
	}
	return got
}

// sessionUpsert は、同じセッションとクライアントへの再発行が、最初の発行の時刻を保って最後の発行の時刻を進めることを確かめる。
//
//spec:covers REQ-OAUTH2-025: ID トークンを発行したクライアントをログインセッションごとに一件だけ記録し、最初と最後の発行の時刻を読み戻すこと。
func sessionUpsert(t *testing.T, f Fixture) {
	t.Helper()
	later := f.Now.Add(time.Minute)
	upsert(t, f, f.Sid, f.ClientID, f.Now)
	upsert(t, f, f.Sid, f.ClientID, later)
	got := listBySid(t, f, f.TenantID, f.Sid)
	if len(got) != 1 {
		t.Fatalf("ListBySid = %+v、1 件のはず", got)
	}
	testing_roundtrip.AssertEqual(t, logoutdomain.ClientSession{
		TenantID: f.TenantID, Sid: f.Sid, ClientID: f.ClientID, FirstIssuedAt: f.Now, LastIssuedAt: later,
	}, *got[0])
}

// sessionListBySid は、バックチャネルログアウトの配信先が、そのテナントのそのセッションのクライアントに限られることを確かめる。
//
//spec:covers REQ-OAUTH2-025: セッションの失効で通知するクライアントは、そのテナントのそのセッションで ID トークンを受け取ったクライアントだけであること。
func sessionListBySid(t *testing.T, f Fixture) {
	t.Helper()
	upsert(t, f, f.Sid, f.ClientID, f.Now)
	upsert(t, f, f.Sid, f.OtherClientID, f.Now)
	upsert(t, f, f.OtherSid, f.ClientID, f.Now)
	got := listBySid(t, f, f.TenantID, f.Sid)
	clients := map[string]bool{}
	for _, session := range got {
		if session.Sid != f.Sid || session.TenantID != f.TenantID {
			t.Fatalf("ほかのセッションの記録が現れた: %+v", session)
		}
		clients[session.ClientID] = true
	}
	if len(got) != 2 || !clients[f.ClientID] || !clients[f.OtherClientID] {
		t.Fatalf("ListBySid = %+v、二つのクライアントのはず", got)
	}
	if other := listBySid(t, f, f.OtherTenantID, f.Sid); len(other) != 0 {
		t.Fatalf("別のテナントの ListBySid = %+v、空のはず", other)
	}
}

// sessionDeleteForClient は、アプリケーションの削除が、そのクライアントの記録だけを消すことを確かめる。
//
//spec:covers REQ-OAUTH2-035: クライアントの削除はそのクライアントのセッションの記録を消し、ほかのクライアントの記録を残すこと。
func sessionDeleteForClient(t *testing.T, f Fixture) {
	t.Helper()
	cleaner, ok := f.Sessions.(clientCleaner)
	if !ok {
		t.Fatalf("%T はアプリケーションの削除に要る DeleteForClient を持たない", f.Sessions)
	}
	upsert(t, f, f.Sid, f.ClientID, f.Now)
	upsert(t, f, f.Sid, f.OtherClientID, f.Now)
	if err := cleaner.DeleteForClient(context.Background(), f.TenantID, f.ClientID); err != nil {
		t.Fatalf("DeleteForClient: %v", err)
	}
	got := listBySid(t, f, f.TenantID, f.Sid)
	if len(got) != 1 || got[0].ClientID != f.OtherClientID {
		t.Fatalf("削除の後の ListBySid = %+v、ほかのクライアントだけのはず", got)
	}
}

func notification(f Fixture) *logoutdomain.LogoutNotification {
	return &logoutdomain.LogoutNotification{
		ID: f.NewID(), TenantID: f.TenantID, Sid: f.Sid, ClientID: f.ClientID, LogoutTokenJTI: f.NewID(),
		TargetURI: "https://client.example/logout", State: logoutdomain.LogoutNotificationPending, CreatedAt: f.Now,
		Subject: f.NewID(), Issuer: "https://idp.example/realms/a", SigningAlgorithm: signingdomain.SigAlgPS256,
	}
}

// notificationRoundTrip は、配信の記録の保存と更新を、すべての項目で読み戻すことを確かめる。配信のジョブは読み出した
// 通知の宛先と jti でログアウトトークンを作り、状態と試行の回数で再試行を決める。
//
//spec:covers REQ-OAUTH2-025: ログアウトの通知の宛先、jti、状態、試行の回数、最後のエラー、ジョブ、配信の時刻を、保存と更新のどちらの後もすべて読み戻すこと。
func notificationRoundTrip(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	n := notification(f)
	if err := f.Notifications.Create(ctx, n); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := f.Notifications.FindByID(ctx, f.TenantID, n.ID)
	if err != nil || got == nil {
		t.Fatalf("FindByID = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *n, *got)
	other := *n
	other.TargetURI = "https://other.example/logout"
	testing_invariants.RequireCreateKeepsExisting(t, &other,
		func(v *logoutdomain.LogoutNotification) error { return f.Notifications.Create(ctx, v) },
		func() (*logoutdomain.LogoutNotification, error) {
			return f.Notifications.FindByID(ctx, f.TenantID, n.ID)
		})
	lastError, jobID, deliveredAt := "timeout", f.NewID(), f.Now.Add(time.Minute)
	n.State, n.Attempts, n.LastError, n.JobID, n.DeliveredAt = logoutdomain.LogoutNotificationDelivered, 2, &lastError, &jobID, &deliveredAt
	testing_roundtrip.RequireFullyPopulated(t, *n)
	if linked, err := f.Notifications.LinkJob(ctx, f.TenantID, n.ID, jobID); err != nil || !linked {
		t.Fatalf("LinkJob = (%v, %v)、関連付けるはず", linked, err)
	}
	// 主体はジョブの引数に渡っているので、通知には残らない。
	n.Subject = ""
	if recorded, err := f.Notifications.RecordAttempt(ctx, n); err != nil || !recorded {
		t.Fatalf("RecordAttempt = (%v, %v)、記録するはず", recorded, err)
	}
	got, err = f.Notifications.FindByID(ctx, f.TenantID, n.ID)
	if err != nil || got == nil {
		t.Fatalf("更新の後の FindByID = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *n, *got)
	late, lateError := *n, "late"
	late.State, late.Attempts, late.LastError, late.DeliveredAt = logoutdomain.LogoutNotificationFailed, 3, &lateError, nil
	if recorded, err := f.Notifications.RecordAttempt(ctx, &late); err != nil || recorded {
		t.Fatalf("確定した通知への RecordAttempt = (%v, %v)、記録しないはず", recorded, err)
	}
	got, err = f.Notifications.FindByID(ctx, f.TenantID, n.ID)
	if err != nil || got == nil {
		t.Fatalf("遅れた試行の後の FindByID = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *n, *got)
}

// notificationTenant は、別のテナントからは通知を引けないことを確かめる。配信のジョブはジョブのテナントで通知を引く。
//
//spec:covers REQ-OAUTH2-025: 別のテナントを指定したログアウトの通知の取得は見つからないこと。
func notificationTenant(t *testing.T, f Fixture) {
	t.Helper()
	n := notification(f)
	if err := f.Notifications.Create(context.Background(), n); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got, err := f.Notifications.FindByID(context.Background(), f.OtherTenantID, n.ID); err != nil || got != nil {
		t.Fatalf("別のテナントの FindByID = (%+v, %v)、nil のはず", got, err)
	}
	if linked, err := f.Notifications.LinkJob(context.Background(), f.OtherTenantID, n.ID, f.NewID()); err != nil || linked {
		t.Fatalf("別のテナントの LinkJob = (%v, %v)、関連付けないはず", linked, err)
	}
}

// undispatched は、f のテナントの未投入の通知を、一件ずつのページで最後まで読む。
func undispatched(t *testing.T, f Fixture) []string {
	t.Helper()
	var ids []string
	var after *logoutdomain.LogoutNotification
	for {
		page, err := f.Notifications.ListUndispatched(context.Background(), after, 1)
		if err != nil {
			t.Fatalf("ListUndispatched: %v", err)
		}
		if len(page) == 0 {
			return ids
		}
		after = page[0]
		if after.TenantID == f.TenantID {
			ids = append(ids, after.ID)
		}
	}
}

// notificationUndispatched は、配送のジョブを持たない Pending の通知だけが投入の対象になり、関連付けが一度だけ成り立つことを確かめる。
// 投入の処理は、関連付けに負けたら自身のジョブを巻き戻すので、二度目の関連付けが成功するとジョブが重複する。
//
//spec:covers REQ-OAUTH2-025: 投入の対象は、ジョブを持たず、配送を終えておらず、発行者を持つ通知を作成の順に並べたものであること。ジョブの関連付けは最初の一度だけ成り立ち、通知から主体を消すこと。
func notificationUndispatched(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	first, second, third := notification(f), notification(f), notification(f)
	second.CreatedAt = f.Now.Add(time.Second)
	third.CreatedAt = f.Now.Add(2 * time.Second)
	withoutIssuer, failed := notification(f), notification(f)
	withoutIssuer.Issuer = ""
	failed.State = logoutdomain.LogoutNotificationFailed
	for _, n := range []*logoutdomain.LogoutNotification{third, failed, first, withoutIssuer, second} {
		if err := f.Notifications.Create(ctx, n); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	if got, want := undispatched(t, f), []string{first.ID, second.ID, third.ID}; !slices.Equal(got, want) {
		t.Fatalf("未投入の通知 = %v, want %v", got, want)
	}

	jobID := f.NewID()
	if linked, err := f.Notifications.LinkJob(ctx, f.TenantID, second.ID, jobID); err != nil || !linked {
		t.Fatalf("LinkJob = (%v, %v)、関連付けるはず", linked, err)
	}
	for name, id := range map[string]string{"関連付けた通知": second.ID, "配送を終えた通知": failed.ID} {
		if linked, err := f.Notifications.LinkJob(ctx, f.TenantID, id, f.NewID()); err != nil || linked {
			t.Fatalf("%sの LinkJob = (%v, %v)、関連付けないはず", name, linked, err)
		}
	}
	if got, err := f.Notifications.FindByID(ctx, f.TenantID, second.ID); err != nil || got == nil || got.JobID == nil || *got.JobID != jobID {
		t.Fatalf("FindByID = (%+v, %v)、最初のジョブ %s のはず", got, err, jobID)
	}
	if got, want := undispatched(t, f), []string{first.ID, third.ID}; !slices.Equal(got, want) {
		t.Fatalf("関連付けた後の未投入の通知 = %v, want %v", got, want)
	}
}
