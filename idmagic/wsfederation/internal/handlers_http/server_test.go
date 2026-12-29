package handlers_http_test

import (
	"context"
	"net/http"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	claimports "github.com/ambi/idmagic/idmagic/claimmapping/ports"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	samltoken "github.com/ambi/idmagic/idmagic/shared/security/tokens_saml"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/wsfederation"
	wsfedhttp "github.com/ambi/idmagic/idmagic/wsfederation/internal/handlers_http"
)

const (
	testIssuer = "https://idp.example"
	// correctPassword は、パスワード認証のダブルが受け入れる唯一のパスワードである。
	correctPassword = "correct-password"
)

// wsfedServer は、WS-Federation の経路だけを組み立てる入力である。
//
// WS-Federation 以外のモジュールは組み立てない。相手のモジュールのポートは、保存先なら所有する
// モジュールの PostgreSQL の実装を、判断なら固定の判断を返すダブルを渡す。ほかのモジュールと結線した
// 振る舞いは、組み立て地点のテストが確かめる。
type wsfedServer struct {
	WsFederation wsfederation.Module
	// Issuer が空なら testIssuer である。
	Issuer           string
	UserRepo         userports.UserRepository
	AttrSchemaRepo   claimports.TenantAttributeSchemaRepo
	FederationSigner samltoken.SignerProvider
	// AuthnResolver は、サインインが読むログインセッションであり、管理 API の要求を認証する
	// セッションでもある。組み立て地点の Authentication と同じく、一つの解決器が両方を担う。
	AuthnResolver authdomain.AuthenticationContextResolver
	Emit          func(spec.DomainEvent)
	// ApplicationGate が nil なら、どの RP とアプリも許可する。
	ApplicationGate wsfedhttp.ApplicationGate
	// Passwords が nil なら、UserRepo の User を correctPassword だけで認証するダブルを使う。
	Passwords signinports.PasswordAuthenticator
	// SourceOwnership は取り込み元の管理下の User を選ぶ。nil なら取り込み元のない構成である。
	SourceOwnership userports.UserSourceOwnershipGuard
	// Identities は管理 API に提示する API アクセストークンである。nil ならトークンは認証されない。
	Identities *testing_http.Identities
}

func newWsFedServer(t *testing.T, s wsfedServer) *echo.Echo {
	t.Helper()
	issuer := s.Issuer
	if issuer == "" {
		issuer = testIssuer
	}
	emit := s.Emit
	if emit == nil {
		emit = func(spec.DomainEvent) {}
	}
	gate := s.ApplicationGate
	if gate == nil {
		gate = fixedApplicationGate{decision: appdomain.ApplicationAccessDecision{Allowed: true}}
	}
	passwords := s.Passwords
	if passwords == nil {
		passwords = usernamePasswords{users: s.UserRepo}
	}
	module := s.WsFederation
	if module.ValidateIdentifier == nil {
		// 取り込み元のコネクターを持たない組み立てと同じく、ディレクトリの代替のサインイン名を受けない。
		module.ValidateIdentifier = wsfederation.UsernameTokenIdentifierValidator(s.AttrSchemaRepo, nil)
	}
	authenticator := &support.Authenticator{
		Sessions:   resolvedSessions{resolver: s.AuthnResolver},
		Principals: idmanagement.Module{UserRepo: s.UserRepo}.Principals(),
	}
	if s.Identities != nil {
		authenticator.AccessTokens = s.Identities
		authenticator.ApiTokens = s.Identities
	}
	deps := support.Deps{Issuer: issuer, Contract: spec.CurrentRuntimeContract(), Emit: emit}
	hostTenant, pathTenant := tenancy.Module{}.HTTPMiddleware(issuer, "")
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		module.Register(g, deps, authenticator, gate,
			wsfederation.Sessions{AuthnResolver: s.AuthnResolver},
			noSecondFactors{}, s.UserRepo, s.FederationSigner,
			oauth2.NewPostgresModule(rows.Isolated(t)).ClientAssertionReplayStore, passwords,
			s.AttrSchemaRepo, s.SourceOwnership)
	})
}

// fixedApplicationGate は、Application のアクセスの判定として決まった判断を返す。
// アプリのエンドポイントの判定では、判断に問われたアプリを入れて返す。
// 割り当てとサインインポリシーから判断を導く規則は Application のテストが、その判断が
// フェデレーションの入口に効く結線は組み立て地点のテストが確かめる。
type fixedApplicationGate struct {
	decision appdomain.ApplicationAccessDecision
}

func (g fixedApplicationGate) EvaluateApplicationAccess(
	context.Context, string, appdomain.ApplicationProtocolType, string, string, policydomain.SignInAuthentication, string,
) (appdomain.ApplicationAccessDecision, error) {
	return g.decision, nil
}

func (g fixedApplicationGate) EvaluateAccessToApplication(
	_ context.Context, _, applicationID, _ string, _ policydomain.SignInAuthentication, _ string,
) (appdomain.ApplicationAccessDecision, error) {
	decision := g.decision
	decision.ApplicationID = applicationID
	return decision, nil
}

// usernamePasswords は、UsernameToken のパスワード認証として、default テナントの User を
// correctPassword だけで認証するダブルである。
//
// 試行の制限、失敗の監査、パスワードの期限と必須操作の規則は Authentication が持ち、WS-Trust と
// 結線した振る舞いは組み立て地点のテストが確かめる。ここでは WS-Trust が UsernameToken の値を
// 渡し、返った判断に従って発行するか拒否するかを観測する。
type usernamePasswords struct {
	users userports.UserRepository
	// changeRequired は、認証した User にパスワードの変更を求める判断を返す。
	changeRequired bool
}

func (p usernamePasswords) AuthenticatePassword(ctx context.Context, in signinports.PasswordAttempt) (signinports.PasswordOutcome, error) {
	user, err := p.users.FindByUsername(ctx, tenancydomain.DefaultTenantID, in.Username)
	if err != nil {
		return signinports.PasswordOutcome{}, err
	}
	if user == nil || in.Password != correctPassword {
		return signinports.PasswordOutcome{Refusal: signinports.PasswordRefusalInvalidCredentials}, nil
	}
	return signinports.PasswordOutcome{User: user, PasswordChangeRequired: p.changeRequired}, nil
}

// sourcedUsers は、取り込み元の管理下の User の判定として、決まった User だけを選ぶダブルである。
type sourcedUsers map[string]bool

func (s sourcedUsers) SourceManagedUserIDs(_ context.Context, _ string, userIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range userIDs {
		if s[id] {
			out[id] = true
		}
	}
	return out, nil
}

// noSecondFactors は、どの利用者も第二要素を持たない Authentication の手順である。
// 第二要素の照合の待ちと照合は Authentication が持ち、Entra の MFA の要求と結線した振る舞いは
// 組み立て地点のテストが確かめる。
type noSecondFactors struct{}

func (noSecondFactors) SecondFactorMethods(*echo.Context, string) []string { return nil }

func (noSecondFactors) RequireSecondFactor(context.Context, *echo.Context, string) (*authdomain.AuthenticationContext, error) {
	return nil, nil //nolint:nilnil // 第二要素を持たないので、待ちにするセッションはない。
}

func (noSecondFactors) PendingPath(*echo.Context, *authdomain.AuthenticationContext) string {
	return ""
}

// resolvedSessions は、管理 API の要求を AuthnResolver が解決するログインセッションで認証する。
type resolvedSessions struct {
	resolver authdomain.AuthenticationContextResolver
}

func (s resolvedSessions) ResolveSession(ctx context.Context, header http.Header) (support.Authentication, error) {
	if s.resolver == nil {
		return nil, nil //nolint:nilnil // 解決器がなければ Cookie は未認証のまま。
	}
	authn, err := s.resolver.Resolve(ctx, authdomain.HTTPHeadersAdapter{H: header})
	if err != nil || authn == nil {
		// nil の *AuthenticationContext を包むと、呼び出し元の nil 判定を素通りする。
		return nil, err
	}
	return authn, nil
}

func (resolvedSessions) EndSession(context.Context, string) error { return nil }
