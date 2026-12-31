package main

// 業務データの変更に伴うジョブが、投入の拒否や停止で失われないことを、本番と同じ組み立ての API と worker で確かめる。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// limitActiveJobs は、テナントが同時に持てるジョブの数を limit にする。
func (s *workerStack) limitActiveJobs(t *testing.T, limit int) {
	t.Helper()
	if err := s.deps.Tenancy.QuotaRepo.SetQuota(s.tenantCtx, s.tenantID, &tenancydomain.TenantQuota{ActiveJobs: &limit}); err != nil {
		t.Fatal(err)
	}
}

func (s *workerStack) jobsOf(t *testing.T, kind jobsdomain.JobKind) []*jobsdomain.Job {
	t.Helper()
	found, err := s.deps.Jobs.Repo.ListByTenantAndKinds(s.tenantCtx, s.tenantID, []jobsdomain.JobKind{kind}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(found, func(job *jobsdomain.Job) bool { return job.Status == jobsdomain.StatusCanceled })
}

// refreshHash は、signedInToClients が i 番目のクライアントに発行したリフレッシュトークンのハッシュである。
func refreshHash(i int) string { return "durable-refresh-" + strconv.Itoa(i) }

// signedInToClients は、count 件のクライアントでトークンを受け取ったログインセッションを返す。
func (s *workerStack) signedInToClients(t *testing.T, count int) string {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	userID, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	if err := testing_put.User(s.tenantCtx, s.deps.IdManagement.UserRepo, &userdomain.User{
		ID: userID, TenantID: s.tenantID, PreferredUsername: "logout-" + userID,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	sid := s.session(t, userID)
	for i := range count {
		clientID, err := spec.NewUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		if err := testing_oauth2.PutClient(s.tenantCtx, s.deps.OAuth2.ClientRepo, &oauthdomain.OAuth2Client{
			TenantID: s.tenantID, ClientID: clientID, ClientType: spec.ClientPublic,
			RedirectURIs: []string{"https://rp.example/callback"}, GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode},
			ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}, TokenEndpointAuthMethod: oauthdomain.AuthMethodNone,
			Scope: "openid", IDTokenSignedResponseAlg: signingdomain.SigAlgRS256, FapiProfile: oauthdomain.FapiNone, CreatedAt: now, UpdatedAt: now,
			BackChannelLogoutURI: new("https://rp-" + strconv.Itoa(i) + ".example/logout"),
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.deps.OAuth2.ClientSessionStore.Upsert(s.tenantCtx, &oauthdomain.ClientSession{
			TenantID: s.tenantID, Sid: sid, ClientID: clientID, FirstIssuedAt: now, LastIssuedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
		tokenID, err := spec.NewUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		if err := s.deps.OAuth2.RefreshStore.Create(s.tenantCtx, &oauthdomain.RefreshTokenRecord{
			ID: tokenID, FamilyID: tokenID, TenantID: s.tenantID, Hash: refreshHash(i), ClientID: clientID, UserID: userID, Sid: &sid,
			Scopes: []string{"openid", "offline_access"}, IssuedAt: now, ExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(24 * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}
	return sid
}

func (s *workerStack) endSession(t *testing.T, sid string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, s.issuer+"/realms/default/end_session", http.NoBody)
	req.AddCookie(&http.Cookie{Name: authentication.SessionCookie, Value: sid})
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("end_session: status=%d body=%s, want 303", rec.Code, rec.Body.String())
	}
	if session, err := s.deps.Authentication.SessionStore.Find(s.tenantCtx, sid, time.Now().UTC()); err != nil || session != nil {
		t.Fatalf("ログアウトの後のセッション = (%+v, %v), want 失効", session, err)
	}
}

// ジョブを投入できない間のログアウトは、失効の直後に API が止まった場合と同じ状態を残す。
//
//spec:covers REQ-OAUTH2-025: 配信のジョブを投入できないログアウトも、セッションとリフレッシュトークンを失効させて成功し、投入できるようになった後に、参加したすべての RP へのジョブが一つずつ投入されること。
func TestLogoutNotificationsSurviveARefusedEnqueue(t *testing.T) {
	const kind = oauthdomain.KindBackChannelLogoutDelivery
	s := newWorkerStackOn(t, pgtest.NewDatabase(t), nil)
	sid := s.signedInToClients(t, 3)
	s.limitActiveJobs(t, 0)
	s.endSession(t, sid)
	for i := range 3 {
		if token, err := s.deps.OAuth2.RefreshStore.FindByHash(s.tenantCtx, refreshHash(i)); err != nil || token == nil || !token.Revoked {
			t.Fatalf("ログアウトの後のリフレッシュトークン = (%+v, %v), want 失効", token, err)
		}
	}
	s.startWorker(t, nil, newTestClock())
	time.Sleep(200 * time.Millisecond)
	if refused := s.jobsOf(t, kind); len(refused) != 0 {
		t.Fatalf("上限の間に投入したジョブ = %d 件, want 0", len(refused))
	}

	s.limitActiveJobs(t, 100)
	eventually(t, 10*time.Second, func() bool { return len(s.jobsOf(t, kind)) >= 3 }, func() string {
		return "配信のジョブ = " + strconv.Itoa(len(s.jobsOf(t, kind))) + " 件, want 3"
	})
	// 周期を重ねても、同じ通知のジョブを増やさない。
	time.Sleep(200 * time.Millisecond)
	notifications := map[string]bool{}
	delivered := s.jobsOf(t, kind)
	for _, job := range delivered {
		var params struct {
			NotificationID string `json:"notification_id"`
		}
		if err := json.Unmarshal(job.Params, &params); err != nil {
			t.Fatal(err)
		}
		notifications[params.NotificationID] = true
	}
	if len(delivered) != 3 || len(notifications) != 3 {
		t.Fatalf("ジョブ = %d 件、通知 = %d 件, want どちらも 3", len(delivered), len(notifications))
	}
}

//spec:covers REQ-IDMANAGEMENT-066: 全件の再評価を予約できない有効化と保存を拒否し、規則を変えないこと。予約できるときは両方が確定すること。
func TestDynamicRuleChangesOnlyTogetherWithItsReevaluation(t *testing.T) {
	const kind = jobsdomain.KindDynamicGroupReconcile
	s := newWorkerStackOn(t, pgtest.NewDatabase(t), nil)
	group := s.adminRequest(t, http.MethodPost, "/groups", map[string]any{
		"name": "durable", "membership_type": "dynamic", "dynamic_rule": map[string]any{"expression": `user.email_verified == true`},
	}, http.StatusCreated)
	groupID, _ := group["id"].(string)
	rulePath := "/groups/" + groupID + "/dynamic-rule"
	requireRule := func(version int64, enabled bool, jobs int) {
		t.Helper()
		rule, err := s.deps.IdManagement.GroupRepo.FindDynamicRule(s.tenantCtx, s.tenantID, groupID)
		if err != nil || rule == nil || rule.Version != version || rule.Enabled != enabled {
			t.Fatalf("rule = (%+v, %v), want version %d enabled %v", rule, err, version, enabled)
		}
		if got := s.jobsOf(t, kind); len(got) != jobs {
			t.Fatalf("再評価のジョブ = %d 件, want %d", len(got), jobs)
		}
	}

	s.limitActiveJobs(t, 0)
	s.adminRequest(t, http.MethodPost, rulePath+"/enable", nil, http.StatusUnprocessableEntity)
	requireRule(1, false, 0)

	s.limitActiveJobs(t, 1)
	s.adminRequest(t, http.MethodPost, rulePath+"/enable", nil, http.StatusOK)
	requireRule(2, true, 1)

	s.adminRequest(t, http.MethodPut, rulePath, map[string]any{"expression": `user.email_verified == false`}, http.StatusUnprocessableEntity)
	requireRule(2, true, 1)
}
