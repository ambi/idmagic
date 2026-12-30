package testing_contract

import (
	"testing"
	"time"

	authorizationdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/domain"
	authorizationports "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

type CodeFixture struct {
	Store   authorizationports.AuthorizationCodeStore
	Tenants Tenants
	Now     time.Time
}

// RunAuthorizationCodes は、認可コードのストアがコードの交換に示す約束を検査する。
func RunAuthorizationCodes(t *testing.T, newFixture func(*testing.T) CodeFixture) {
	t.Helper()
	run(t, newFixture,
		promise[CodeFixture]{"往復", codeRoundTrip},
		promise[CodeFixture]{"発行したテナント", codeTenant},
		promise[CodeFixture]{"単回の交換", codeRedeemOnce},
		promise[CodeFixture]{"期限切れの記録", codeMarkExpired},
		promise[CodeFixture]{"発行したトークンの紐付け", codeLinks},
	)
}

func newCode(t *testing.T, f CodeFixture) *authorizationdomain.AuthorizationCodeRecord {
	t.Helper()
	return &authorizationdomain.AuthorizationCodeRecord{
		Code: "code-contract-" + newUUID(t), TenantID: f.Tenants.Owner.ID, AuthorizationRequestID: newUUID(t),
		ClientID: newUUID(t), UserID: newUUID(t), Scopes: []string{"openid"}, RedirectURI: "https://client.example.test/cb",
		State: spec.AuthCodeRecordIssued, AuthTime: f.Now.Unix(), IssuedAt: f.Now, ExpiresAt: f.Now.Add(time.Minute),
	}
}

func saveCode(t *testing.T, f CodeFixture, rec *authorizationdomain.AuthorizationCodeRecord) {
	t.Helper()
	if err := f.Store.Create(f.Tenants.In(f.Tenants.Owner), rec); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

func findCode(t *testing.T, f CodeFixture, code string) *authorizationdomain.AuthorizationCodeRecord {
	t.Helper()
	got, err := f.Store.Find(f.Tenants.In(f.Tenants.Owner), code)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	return got
}

// codeRoundTrip は、保存した項目をすべて読み戻すことを確かめる。交換は、読み出した記録のクライアント、
// リダイレクト URI とその省略、PKCE、リソースで要求を照合し、nonce、認証、sid、認可詳細を ID トークンと
// リフレッシュトークンへ引き継ぎ、状態と紐付けたトークンで再提示を扱う。
//
//spec:covers REQ-OAUTH2-005, REQ-OAUTH2-022: 認可コードの記録が照合と発行に使う項目と、再提示の失効に使う紐付けを、すべて保存して読み戻すこと。
func codeRoundTrip(t *testing.T, f CodeFixture) {
	t.Helper()
	if got := findCode(t, f, "code-contract-unknown"); got != nil {
		t.Fatalf("存在しないコードで記録を返した: %+v", got)
	}
	nonce, acr, sid, resource, family, jti := "nonce-contract", "urn:idmagic:acr:mfa", newUUID(t), "https://mcp.example.test/", newUUID(t), newUUID(t)
	redeemedAt := f.Now.Add(time.Second)
	full := newCode(t, f)
	full.RedirectURIOmitted = true
	full.CodeChallenge, full.CodeChallengeMethod = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", spec.CodeChallengeMethodS256
	full.Nonce, full.AMR, full.ACR, full.Sid, full.Resource = &nonce, []string{"pwd", "otp"}, &acr, &sid, &resource
	full.AuthorizationDetails = []spec.AuthorizationDetail{{
		Type: "payment_initiation", Locations: []string{"https://rs.example.test"}, Actions: []string{"initiate"},
		Datatypes: []string{"account"}, Identifier: "payment-1", Privileges: []string{"admin"}, Fields: map[string]any{"currency": "JPY"},
	}}
	full.State, full.RedeemedAt, full.IssuedFamilyID, full.IssuedAccessJTI = spec.AuthCodeRecordRedeemed, &redeemedAt, &family, &jti
	testing_roundtrip.RequireFullyPopulated(t, *full)
	saveCode(t, f, full)
	got := findCode(t, f, full.Code)
	if got == nil {
		t.Fatal("保存したコードを読めない")
	}
	testing_roundtrip.AssertEqual(t, *full, *got)
	testing_invariants.RequireRejected(t, *full, func(c *authorizationdomain.AuthorizationCodeRecord) error {
		return f.Store.Create(f.Tenants.In(f.Tenants.Owner), c)
	}, func() (*authorizationdomain.AuthorizationCodeRecord, error) { return findCode(t, f, full.Code), nil })
	recreated := *full
	recreated.State, recreated.RedeemedAt, recreated.IssuedFamilyID, recreated.IssuedAccessJTI = spec.AuthCodeRecordIssued, nil, nil, nil
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(c *authorizationdomain.AuthorizationCodeRecord) error {
		return f.Store.Create(f.Tenants.In(f.Tenants.Owner), c)
	}, func() (*authorizationdomain.AuthorizationCodeRecord, error) { return findCode(t, f, full.Code), nil })
}

// codeTenant は、別のテナントから引いたコードを、交換が拒否できることを確かめる。交換は、読み出した記録の
// テナントが要求のテナントと異なれば拒否するので、ストアは他テナントのコードを返さないか、発行したテナントを付けて返す。
//
//spec:covers REQ-OAUTH2-034: 別のテナントから引いた認可コードは、見つからないか、発行したテナントを持つこと。
func codeTenant(t *testing.T, f CodeFixture) {
	t.Helper()
	rec := newCode(t, f)
	saveCode(t, f, rec)
	if got := findCode(t, f, rec.Code); got == nil || got.TenantID != f.Tenants.Owner.ID {
		t.Fatalf("発行したテナントで引いた記録 = %+v", got)
	}
	got, err := f.Store.Find(f.Tenants.In(f.Tenants.Other), rec.Code)
	if err != nil {
		t.Fatalf("別のテナントの Find: %v", err)
	}
	if got != nil && got.TenantID != f.Tenants.Owner.ID {
		t.Fatalf("別のテナントから引いた記録が要求のテナントを持つ: %+v", got)
	}
}

// codeRedeemOnce は、コードの交換が一度だけ成立し、成立した交換が状態と時刻を記録することを確かめる。
//
//spec:covers REQ-OAUTH2-015: 同じ認可コードの交換はストアで一度だけ成立し、二度目は nil を返すこと。
func codeRedeemOnce(t *testing.T, f CodeFixture) {
	t.Helper()
	ctx := f.Tenants.In(f.Tenants.Owner)
	rec := newCode(t, f)
	saveCode(t, f, rec)
	redeemed, err := f.Store.Redeem(ctx, rec.Code, f.Now)
	if err != nil || redeemed == nil || redeemed.State != spec.AuthCodeRecordRedeemed || redeemed.RedeemedAt == nil || !redeemed.RedeemedAt.Equal(f.Now) {
		t.Fatalf("Redeem = (%+v, %v)", redeemed, err)
	}
	if again, err := f.Store.Redeem(ctx, rec.Code, f.Now); err != nil || again != nil {
		t.Fatalf("二度目の Redeem = (%+v, %v)、nil のはず", again, err)
	}
	if got := findCode(t, f, rec.Code); got == nil || got.State != spec.AuthCodeRecordRedeemed {
		t.Fatalf("交換後の記録 = %+v", got)
	}
	if missing, err := f.Store.Redeem(ctx, "code-contract-unknown", f.Now); err != nil || missing != nil {
		t.Fatalf("存在しないコードの Redeem = (%+v, %v)", missing, err)
	}
}

// codeMarkExpired は、期限切れの記録が発行済みのコードだけを Expired にすることを確かめる。交換は、期限の後に
// 提示された発行済みのコードだけを Expired にし、交換済みのコードの状態を変えない。
//
//spec:covers REQ-OAUTH2-005: 期限切れの記録は発行済みのコードだけを Expired にし、交換済みと期限切れのコードには何もしないこと。
func codeMarkExpired(t *testing.T, f CodeFixture) {
	t.Helper()
	ctx := f.Tenants.In(f.Tenants.Owner)
	issued := newCode(t, f)
	saveCode(t, f, issued)
	expired, err := f.Store.MarkExpired(ctx, issued.Code)
	if err != nil || expired == nil || expired.State != spec.AuthCodeRecordExpired {
		t.Fatalf("MarkExpired = (%+v, %v)", expired, err)
	}
	if got := findCode(t, f, issued.Code); got == nil || got.State != spec.AuthCodeRecordExpired {
		t.Fatalf("期限切れにした記録 = %+v", got)
	}
	if again, err := f.Store.MarkExpired(ctx, issued.Code); err != nil || again != nil {
		t.Fatalf("二度目の MarkExpired = (%+v, %v)", again, err)
	}
	if redeemed, err := f.Store.Redeem(ctx, issued.Code, f.Now); err != nil || redeemed != nil {
		t.Fatalf("期限切れのコードの Redeem = (%+v, %v)", redeemed, err)
	}
	used := newCode(t, f)
	saveCode(t, f, used)
	if _, err := f.Store.Redeem(ctx, used.Code, f.Now); err != nil {
		t.Fatalf("Redeem: %v", err)
	}
	if again, err := f.Store.MarkExpired(ctx, used.Code); err != nil || again != nil {
		t.Fatalf("交換済みのコードの MarkExpired = (%+v, %v)", again, err)
	}
	if got := findCode(t, f, used.Code); got == nil || got.State != spec.AuthCodeRecordRedeemed {
		t.Fatalf("交換済みのコード = %+v、Redeemed のままのはず", got)
	}
}

// codeLinks は、交換で発行したリフレッシュトークンのファミリーとアクセストークンの jti を紐付け、互いを消さずに
// 読み戻すことを確かめる。再提示は、紐付けたファミリーとアクセストークンを失効させる。
//
//spec:covers REQ-OAUTH2-005: 交換で発行したトークンの紐付けを読み戻し、存在しないコードへの紐付けは失敗すること。
func codeLinks(t *testing.T, f CodeFixture) {
	t.Helper()
	ctx := f.Tenants.In(f.Tenants.Owner)
	rec := newCode(t, f)
	saveCode(t, f, rec)
	if _, err := f.Store.Redeem(ctx, rec.Code, f.Now); err != nil {
		t.Fatalf("Redeem: %v", err)
	}
	family, jti := newUUID(t), newUUID(t)
	if err := f.Store.LinkFamily(ctx, rec.Code, family); err != nil {
		t.Fatalf("LinkFamily: %v", err)
	}
	if err := f.Store.LinkAccessToken(ctx, rec.Code, jti); err != nil {
		t.Fatalf("LinkAccessToken: %v", err)
	}
	got := findCode(t, f, rec.Code)
	if got == nil || got.IssuedFamilyID == nil || *got.IssuedFamilyID != family || got.IssuedAccessJTI == nil || *got.IssuedAccessJTI != jti || got.State != spec.AuthCodeRecordRedeemed {
		t.Fatalf("紐付けた記録 = %+v", got)
	}
	if err := f.Store.LinkFamily(ctx, "code-contract-unknown", family); err == nil {
		t.Fatal("存在しないコードへの LinkFamily が成功した")
	}
	if err := f.Store.LinkAccessToken(ctx, "code-contract-unknown", jti); err == nil {
		t.Fatal("存在しないコードへの LinkAccessToken が成功した")
	}
}
