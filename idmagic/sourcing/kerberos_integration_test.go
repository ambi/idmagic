//go:build kerberos

package sourcing_test

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/authentication"
	fixture "github.com/ambi/idmagic/idmagic/authentication/testing_kerberos"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/labstack/echo/v5"
	"github.com/otuschhoff/gokrb5/v9/client"
	"github.com/otuschhoff/gokrb5/v9/config"
	"github.com/otuschhoff/gokrb5/v9/gssapi"
	"github.com/otuschhoff/gokrb5/v9/spnego"
)

//spec:covers REQ-AUTHENTICATION-042, REQ-SOURCING-016: AD が発行したチケットと取り込んだ SID の対応でセッションが成立し、無効化と削除予約の後はセッションを増やさない。
func TestSambaKerberosDirectorySignIn(t *testing.T) {
	address := os.Getenv("KERBEROS_KDC_ADDR")
	if address == "" {
		t.Skip("run mise run test-kerberos-ad to start the isolated domain controller")
	}
	_ = os.Getenv("VERIFICATION_RUN_ID")
	sid := os.Getenv("KERBEROS_USER_SID")
	if sid == "" {
		t.Fatal("AD user SID is missing")
	}
	h := newIngestion(t)
	ad := h.enrolled()
	run := h.startRun(ad, "incremental")
	expectResults(t, h.apply(ad, run, "b1", item{"external_id": "guid-alice", "preferred_username": "local-alice", "ad_object_sid": sid}), result{"guid-alice", "created", ""})
	user := h.user("local-alice")
	users := h.identity.UserRepo
	m := authentication.NewPostgresModule(rows.Isolated(t), nil, nil)
	m.SessionManager = m.NewSessionManager()
	m.AuthnResolver = m.SessionManager
	f := fixture.New(t)
	f.Config.Bindings = nil
	f.Config.DirectoryConnectorID = ad.id
	f.Config.KeytabFile = os.Getenv("KERBEROS_KEYTAB_FILE")
	if _, err := m.ConfigureNegotiate(f.WriteConfiguration(t, user.TenantID, false), users, h.module.ResolveKerberosUser); err != nil {
		t.Fatal(err)
	}
	const issuer = "https://sso.example.com"
	e := echo.New()
	passive := m.NegotiateSignIn(authentication.RouteDeps{Issuer: issuer, UserRepo: users, Emit: func(spec.DomainEvent) {}})
	e.GET("/iwa", func(c *echo.Context) error {
		_, err := passive(c, "/admin", true)
		return err
	})
	configuration, err := config.NewFromString(fmt.Sprintf(`[libdefaults]
 default_realm = EXAMPLE.COM
 dns_lookup_kdc = false
 dns_lookup_realm = false
 udp_preference_limit = 1
[realms]
 EXAMPLE.COM = {
  kdc = %s
 }
`, address))
	if err != nil {
		t.Fatal(err)
	}
	cl, err := client.NewWithPassword("alice", "EXAMPLE.COM", []byte("Test-Alice-Password-123!"), configuration, client.DisablePAReqEncPARep(true))
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Destroy()
	if err := cl.Login(); err != nil {
		t.Fatal(err)
	}
	ticket, key, err := cl.GetServiceTicket(f.Config.ServicePrincipal)
	if err != nil {
		t.Fatal(err)
	}
	bindings, err := gssapi.TLSServerEndPoint(tls.ConnectionState{PeerCertificates: []*x509.Certificate{f.Certificate}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := tenantports.WithTenantID(t.Context(), tenancydomain.DefaultTenantID)
	request := func(cookies []*http.Cookie, token []byte) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, issuer+"/iwa", http.NoBody).WithContext(ctx)
		for _, cookie := range cookies {
			request.AddCookie(cookie)
		}
		if token != nil {
			request.Header.Set("Authorization", "Negotiate "+base64.StdEncoding.EncodeToString(token))
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, request)
		return rec
	}
	signIn := func(want int) {
		t.Helper()
		challenge := request(nil, nil)
		if challenge.Code != http.StatusUnauthorized {
			t.Fatalf("challenge = %d %s", challenge.Code, challenge.Body.String())
		}
		initial, err := spnego.NewNegTokenInitKRB5WithOptions(cl, ticket, key, spnego.KRB5TokenAPREQOptions{GSSAPIFlags: f.GSSAPIFlags, ChannelBindings: &bindings})
		if err != nil {
			t.Fatal(err)
		}
		token, err := (&spnego.SPNEGOToken{Init: true, NegTokenInit: initial}).Marshal()
		if err != nil {
			t.Fatal(err)
		}
		if got := request(challenge.Result().Cookies(), token); got.Code != want {
			t.Fatalf("sign-in = %d %s, want %d", got.Code, got.Body.String(), want)
		}
	}
	signIn(http.StatusSeeOther)
	sessions, err := m.SessionStore.ListBySub(ctx, user.ID, time.Now())
	if err != nil || len(sessions) != 1 || len(sessions[0].AMR) != 1 || sessions[0].AMR[0] != "wia" {
		t.Fatalf("sessions = %+v, %v", sessions, err)
	}
	expectResults(t, h.apply(ad, run, "b2", item{"external_id": "guid-alice", "preferred_username": "local-alice", "ad_object_sid": sid, "enabled": false}), result{"guid-alice", "updated", ""})
	signIn(http.StatusUnauthorized)
	expectResults(t, h.apply(ad, run, "b3", item{"external_id": "guid-alice", "deleted": true}), result{"guid-alice", "deleted", ""})
	signIn(http.StatusUnauthorized)
	after, err := m.SessionStore.ListBySub(ctx, user.ID, time.Now())
	if err != nil || len(after) != 1 || after[0].ID != sessions[0].ID {
		t.Fatalf("sessions after refusals = %+v, %v", after, err)
	}
}
