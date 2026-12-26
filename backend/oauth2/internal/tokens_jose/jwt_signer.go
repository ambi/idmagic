// Package tokens_jose は、用途ごとの JWT の署名と検証を扱う。
// TokenIssuer + TokenIntrospector の両ポートを 1 つの型で実装する。
package tokens_jose

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"

	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	tokendomain "github.com/ambi/idmagic/backend/oauth2/internal/token/domain"
	logoutports "github.com/ambi/idmagic/backend/oauth2/logout/ports"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	jose "github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	"github.com/ambi/idmagic/backend/shared/spec"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

const (
	accessTokenTTLSeconds = 600
	idTokenTTLSeconds     = 3600
	// idJagTTLSeconds は ID-JAG の有効期間である (REQ-OAUTH2-066)。
	idJagTTLSeconds = 300
)

// tokenUseIDToken は ID Token の token_use クレームの値である。
const tokenUseIDToken = "id_token"

type JWTSigner struct {
	Issuer   string
	KeyStore signingports.KeyStore
}

func NewJWTSigner(issuer string, ks signingports.KeyStore) *JWTSigner {
	return &JWTSigner{Issuer: issuer, KeyStore: ks}
}

func (s *JWTSigner) AccessTokenTTLSeconds() int { return accessTokenTTLSeconds }
func (s *JWTSigner) IDTokenTTLSeconds() int     { return idTokenTTLSeconds }

func (s *JWTSigner) SignLogoutToken(ctx context.Context, in logoutports.LogoutTokenInput) (string, error) {
	alg := in.SigningAlgorithm
	if alg == "" {
		// 方式を保存する前にキューへ入れたジョブは、当時の PS256 を使う。
		alg = signingdomain.SigAlgPS256
	}
	key, err := s.idTokenSigningKey(ctx, alg)
	if err != nil {
		return "", err
	}
	claims := map[string]any{
		"iss": in.Issuer, "sub": in.Subject, "aud": in.Audience,
		"iat": in.IssuedAt.Unix(), "jti": in.JTI,
		"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}},
	}
	if in.Sid != "" {
		claims["sid"] = in.Sid
	}
	return jose.SignJWT(key.PrivateKey, string(alg), map[string]any{"kid": key.Kid, "typ": "logout+jwt"}, claims)
}

func (s *JWTSigner) SignAccessToken(ctx context.Context, in oauthports.AccessTokenInput) (string, string, error) {
	var clientID string
	switch {
	case in.ExternalWorkload:
		if in.Client != nil || !strings.HasPrefix(in.Sub, "wag:") || len(in.Audiences) != 1 || in.Audiences[0] == "" || in.ExpiresAt <= 0 ||
			in.WAG == nil || !in.WAG.Valid() {
			return "", "", errors.New("wag: an external workload requires an explicit subject, audience, expiry and issuance")
		}
		clientID = in.Sub
	case in.Client != nil:
		clientID = in.Client.ClientID
	default:
		return "", "", errors.New("access token requires a client")
	}
	if len(in.Audiences) > 0 && !in.ScopesNarrowed && !in.Managed && !in.ToolDiscovery {
		return "", "", errors.New("access token names a resource without narrowing its scopes to the assignments")
	}
	key, err := s.KeyStore.GetActiveKey(ctx, time.Now().UTC())
	if err != nil {
		return "", "", err
	}
	jti, err := randomBase64URL(16)
	if err != nil {
		return "", "", err
	}
	now := nowUnix()
	issuer := tenantports.Issuer(ctx, s.Issuer)
	// aud は AllAccessTokensCarryAudience 不変条件により常に 1 個以上。
	// Audiences が指定されていればそれを使う (RFC 8707 / RFC 8693)。なければ scope から
	// デフォルトの資源を推定する (RFC 9068 §3)。account スコープの資源はレルムの IdMagic API で、
	// その識別子は iss と同じレルムの発行者識別子である。どれにも当たらなければ client_id。
	var aud any = clientID
	switch {
	case len(in.Audiences) == 0 && slices.ContainsFunc(in.Scopes, spec.NamesRealmAPI):
		aud = issuer
	case len(in.Audiences) == 1:
		aud = in.Audiences[0]
	case len(in.Audiences) > 1:
		aud = in.Audiences
	}
	claims := map[string]any{
		"iss":       issuer,
		"sub":       in.Sub,
		"aud":       aud,
		"client_id": clientID,
		"scope":     strings.Join(in.Scopes, " "),
		"jti":       jti,
		"iat":       now,
		"exp":       now + int64(in.LifetimeSeconds(accessTokenTTLSeconds)),
	}
	// 0 は認証の時刻を持たない付与を表す。時刻を補うと認証の新しさを偽るので載せない。
	if in.AuthTime > 0 {
		claims["auth_time"] = in.AuthTime
	}
	if in.ExpiresAt > 0 {
		expiresAt := in.ExpiresAt
		if in.MaxLifetimeSeconds > 0 {
			expiresAt = min(expiresAt, now+int64(in.MaxLifetimeSeconds))
		}
		claims["exp"] = expiresAt
	}
	if in.Managed {
		claims["token_use"] = "managed_api_token"
	}
	if in.ToolDiscovery {
		claims["token_use"] = oauthdomain.McpToolDiscoveryTokenUse
	}
	if in.Act != nil {
		claims["act"] = in.Act
	}
	// RFC 9396 — 構造化詳細を claim としてトークンに束縛する (RS の検証点)。
	if len(in.AuthorizationDetails) > 0 {
		claims["authorization_details"] = in.AuthorizationDetails
	}
	if in.SenderConstraint != nil {
		cnf := map[string]string{}
		switch in.SenderConstraint.Type {
		case spec.SenderConstraintDPoP:
			cnf["jkt"] = in.SenderConstraint.JKT
		case spec.SenderConstraintMTLS:
			cnf["x5t#S256"] = in.SenderConstraint.X5TS256
		}
		claims["cnf"] = cnf
	}
	if len(in.AMR) > 0 {
		claims["amr"] = in.AMR
	}
	if in.ACR != "" {
		claims["acr"] = in.ACR
	}
	// client_credentials トークンが Agent に束縛されているとき、principal を
	// 非人間 identity として識別できるよう agent_id / principal_type を付与する。
	if in.AgentID != "" {
		claims["agent_id"] = in.AgentID
		claims["principal_type"] = oauthdomain.PrincipalTypeAgent
	}
	if in.ExternalWorkload {
		claims["principal_type"] = oauthdomain.PrincipalTypeExternalWorkload
		claims[oauthdomain.WAGIssuanceClaim] = in.WAG.Claim()
	}
	// 発行時に権限を支えた Agent。失効判定が現在の束縛ではなくこの集合を読む (REQ-OAUTH2-012)。
	if len(in.AgentChain) > 0 {
		claims["agent_chain"] = in.AgentChain
	}
	if in.ApprovalRequestID != "" {
		claims["approval_request_id"] = in.ApprovalRequestID
	}
	tok, err := SignPS256(key, map[string]string{"typ": "at+jwt"}, claims)
	if err != nil {
		return "", "", err
	}
	return tok, jti, nil
}

func (s *JWTSigner) SignIDToken(ctx context.Context, in oauthports.IDTokenInput) (string, error) {
	alg, err := in.Client.IDTokenSigningAlgorithm()
	if err != nil {
		return "", err
	}
	key, err := s.idTokenSigningKey(ctx, alg)
	if err != nil {
		return "", err
	}
	now := nowUnix()
	issuer := tenantports.Issuer(ctx, s.Issuer)
	claims := map[string]any{
		"iss":       issuer,
		"sub":       in.User.ID,
		"aud":       in.Client.ClientID,
		"iat":       now,
		"exp":       now + idTokenTTLSeconds,
		"auth_time": in.AuthTime,
		// ID Token を積極的に見分ける印 (draft-05 §4.3.3)。後のクレームは既存のキーを上書きしない。
		"token_use": tokenUseIDToken,
	}
	if in.Nonce != nil && *in.Nonce != "" {
		claims["nonce"] = *in.Nonce
	}
	if in.AtHashFor != "" {
		claims["at_hash"] = atHash(in.AtHashFor)
	}
	if len(in.AMR) > 0 {
		claims["amr"] = in.AMR
	}
	if in.ACR != "" {
		claims["acr"] = in.ACR
	}
	if in.Sid != "" {
		claims["sid"] = in.Sid
	}
	var defs []userdomain.UserAttributeDef
	if in.ResolveAttributeDefs != nil {
		defs, err = in.ResolveAttributeDefs(ctx, in.User.TenantID)
		if err != nil {
			return "", err
		}
	}
	// UserInfo と同じ規則で選んだクレームを載せ、登録済みのクレームと token_use は上書きしない (REQ-OAUTH2-106、107)。
	sub, released, err := tokendomain.ReleasedUserClaims(*in.User, defs, in.Scopes, in.ClaimPolicy)
	if err != nil {
		return "", err
	}
	claims["sub"] = sub
	if len(in.Client.McpEntitlementResourceIDs) != 0 {
		if in.McpEntitlements == nil {
			return "", errors.New("MCP entitlement claims have not been resolved")
		}
		claims[spec.McpEntitlementsClaim] = in.McpEntitlements
	}
	for name, value := range released {
		if _, exists := claims[name]; !exists {
			claims[name] = value
		}
	}
	return jose.SignJWT(key.PrivateKey, string(alg), map[string]any{"kid": key.Kid}, claims)
}

func (s *JWTSigner) idTokenSigningKey(ctx context.Context, alg signingdomain.SignatureAlgorithm) (*signingdomain.SigningKey, error) {
	var usage signingdomain.KeyUsage
	switch alg {
	case signingdomain.SigAlgPS256:
		usage = signingdomain.KeyUsageSigning
	case signingdomain.SigAlgRS256:
		usage = signingdomain.KeyUsageOIDCSigning
	default:
		return nil, errors.New("unsupported ID token signing algorithm")
	}
	key, err := s.KeyStore.GetActiveKey(signingports.WithKeyUsage(ctx, usage), time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if key.Alg != alg {
		return nil, errors.New("ID token signing key algorithm mismatch")
	}
	return key, nil
}

// VerifyIDTokenHint verifies the signature and issuer while exposing claims
// for endpoint-specific checks. Logout may accept an expired hint, whereas
// CIBA checks ExpiresAt before resolving the subject.
func (s *JWTSigner) VerifyIDTokenHint(ctx context.Context, token string) (*oauthports.IDTokenHintClaims, error) {
	payload, err := s.verifyIDToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if iss, _ := payload["iss"].(string); iss != tenantports.Issuer(ctx, s.Issuer) {
		return nil, errors.New("id_token_hint: issuer mismatch")
	}
	claims := &oauthports.IDTokenHintClaims{}
	if v, ok := payload["sub"].(string); ok {
		claims.Subject = v
	}
	if v, ok := payload["sid"].(string); ok {
		claims.Sid = v
	}
	if v, ok := payload["exp"].(float64); ok {
		claims.ExpiresAt = int64(v)
	}
	switch aud := payload["aud"].(type) {
	case string:
		claims.Audience = aud
		claims.Audiences = []string{aud}
	case []any:
		for _, item := range aud {
			if v, ok := item.(string); ok {
				claims.Audiences = append(claims.Audiences, v)
			}
		}
		if len(claims.Audiences) > 0 {
			claims.Audience = claims.Audiences[0]
		}
	}
	// sub と aud が無ければ、hint はどの主体もどのクライアントも指していない。
	// 署名が正しくても主体を決められないので、claim を呼び出し元へ運ばずに拒否する。
	if claims.Subject == "" || claims.Audience == "" {
		return nil, errors.New("id_token_hint: sub and aud are required")
	}
	return claims, nil
}

// IntrospectAccessToken は JWT を全鍵で検証する。
func (s *JWTSigner) IntrospectAccessToken(ctx context.Context, token string) (*oauthports.IntrospectionResult, error) {
	keys, err := s.KeyStore.GetAllKeys(ctx)
	if err != nil {
		return nil, err
	}
	payload, err := verifyPS256AnyKey(token, keys)
	if err != nil {
		// RFC 7662 §2.2: invalid/expired/unparsable token → active:false で 200 OK。
		// 検証エラーは leak しない（呼び出し側 RS のクライアントに署名失敗を知らせない）。
		return &oauthports.IntrospectionResult{Active: false}, nil //nolint:nilerr // intentional per RFC 7662
	}
	if iss, _ := payload["iss"].(string); iss != tenantports.Issuer(ctx, s.Issuer) {
		return &oauthports.IntrospectionResult{Active: false}, nil
	}
	if expF, _ := payload["exp"].(float64); int64(expF) < nowUnix() {
		return &oauthports.IntrospectionResult{Active: false}, nil
	}
	if payload["principal_type"] == oauthdomain.PrincipalTypeExternalWorkload {
		if expiresAt, _ := payload["exp"].(float64); int64(expiresAt) <= nowUnix() {
			return &oauthports.IntrospectionResult{Active: false}, nil
		}
	}
	// 一覧取得用のトークンは MCP サーバーへ渡すだけで、IdMagic のどの入口でも受け付けない
	// (REQ-OAUTH2-096)。/introspect、交換、評価、管理 API と account API の検証がここを通る。
	if use, _ := payload["token_use"].(string); use == oauthdomain.McpToolDiscoveryTokenUse {
		return &oauthports.IntrospectionResult{Active: false}, nil
	}
	res := &oauthports.IntrospectionResult{Active: true}
	if v, ok := payload["token_use"].(string); ok && v == "managed_api_token" {
		res.Managed = true
	}
	if v, ok := payload["jti"].(string); ok {
		res.JTI = v
	}
	if v, ok := payload["client_id"].(string); ok {
		res.ClientID = v
	}
	if v, ok := payload["sub"].(string); ok {
		res.Sub = v
	}
	if v, ok := payload["scope"].(string); ok {
		res.Scope = v
	}
	if v, ok := payload["exp"].(float64); ok {
		res.Exp = int64(v)
	}
	if v, ok := payload["iat"].(float64); ok {
		res.Iat = int64(v)
	}
	if cnf, ok := payload["cnf"].(map[string]any); ok {
		sc := &oauthdomain.SenderConstraint{}
		if jkt, ok := cnf["jkt"].(string); ok {
			sc.Type = spec.SenderConstraintDPoP
			sc.JKT = jkt
		} else if x5t, ok := cnf["x5t#S256"].(string); ok {
			sc.Type = spec.SenderConstraintMTLS
			sc.X5TS256 = x5t
		}
		if sc.Type != "" {
			res.SenderConstraint = sc
		}
	}
	res.Aud = normalizeAudience(payload["aud"])
	if v, ok := payload["principal_type"].(string); ok {
		res.PrincipalType = v
	}
	if issuance, ok := oauthdomain.ParseWAGIssuance(payload[oauthdomain.WAGIssuanceClaim]); ok && res.PrincipalType == oauthdomain.PrincipalTypeExternalWorkload {
		res.WAG = &issuance
	}
	if v, ok := payload["agent_id"].(string); ok {
		res.AgentID = v
	}
	if v, ok := payload["approval_request_id"].(string); ok {
		res.ApprovalRequestID = v
	}
	if v, ok := payload["auth_time"].(float64); ok {
		res.AuthTime = int64(v)
	}
	if methods, ok := payload["amr"].([]any); ok {
		for _, method := range methods {
			if value, ok := method.(string); ok {
				res.AMR = append(res.AMR, value)
			}
		}
	}
	if v, ok := payload["acr"].(string); ok {
		res.ACR = v
	}
	if chain, ok := payload["agent_chain"].([]any); ok {
		for _, v := range chain {
			if id, ok := v.(string); ok {
				res.AgentChain = append(res.AgentChain, id)
			}
		}
	}
	if act, ok := payload["act"].(map[string]any); ok {
		res.Act = act
	}
	if mayAct, ok := payload["may_act"].(map[string]any); ok {
		res.MayAct = mayAct
	}
	if raw, ok := payload["authorization_details"]; ok {
		if encoded, err := json.Marshal(raw); err == nil {
			var details []spec.AuthorizationDetail
			if json.Unmarshal(encoded, &details) == nil {
				res.AuthorizationDetails = details
			}
		}
	}
	return res, nil
}

// normalizeAudience は JWT の aud claim (単一文字列 / 文字列配列) を []string に正規化する。
func normalizeAudience(v any) []string {
	switch typed := v.(type) {
	case string:
		if typed == "" {
			return nil
		}
		return []string{typed}
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return typed
	}
	return nil
}

// =====================================================================
// PS256 署名・検証ヘルパ (jose ライブラリ非依存)
// =====================================================================

// SignPS256 は署名鍵を共有の PS256 署名関数の入力へ変換する。
func SignPS256(key *signingdomain.SigningKey, extraHeader map[string]string, claims map[string]any) (string, error) {
	return jose.SignPS256(key.PrivateKey, key.Kid, extraHeader, claims)
}

func verifyPS256AnyKey(token string, keys []*signingdomain.SigningKey) (map[string]any, error) {
	return verifyAnyKey(token, keys, "PS256")
}

// verifyIDToken は ID トークンだけの候補を読む。アクセストークンと ID-JAG の検証へ
// RS256 の許可を広げず、期限切れの hint を許すかどうかは呼び出し元で判断する。
func (s *JWTSigner) verifyIDToken(ctx context.Context, token string) (map[string]any, error) {
	for _, candidate := range []struct {
		usage signingdomain.KeyUsage
		alg   string
	}{
		{signingdomain.KeyUsageSigning, "PS256"},
		{signingdomain.KeyUsageOIDCSigning, "RS256"},
	} {
		keys, err := s.KeyStore.GetAllKeys(signingports.WithKeyUsage(ctx, candidate.usage))
		if err != nil {
			return nil, err
		}
		if payload, err := verifyAnyKey(token, keys, candidate.alg); err == nil {
			return payload, nil
		}
	}
	return nil, errors.New("ID token signature verification failed")
}

func verifyAnyKey(token string, keys []*signingdomain.SigningKey, expectedAlg string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed JWT")
	}
	hb, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	var header map[string]any
	if err := json.Unmarshal(hb, &header); err != nil {
		return nil, err
	}
	alg, _ := header["alg"].(string)
	if alg != expectedAlg {
		return nil, fmt.Errorf("alg %q not allowed", alg)
	}
	kid, _ := header["kid"].(string)
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	for _, k := range keys {
		if kid != "" && k.Kid != kid {
			continue
		}
		if string(k.Alg) != expectedAlg {
			continue
		}
		pub, ok := k.PublicKey.(*rsa.PublicKey)
		if !ok {
			continue
		}
		var verifyErr error
		switch expectedAlg {
		case "PS256":
			verifyErr = rsa.VerifyPSS(pub, crypto.SHA256, digest[:], sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
		case "RS256":
			verifyErr = rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig)
		default:
			return nil, errors.New("unsupported signing algorithm")
		}
		if verifyErr == nil {
			pb, err := base64.RawURLEncoding.DecodeString(parts[1])
			if err != nil {
				return nil, err
			}
			var payload map[string]any
			if err := json.Unmarshal(pb, &payload); err != nil {
				return nil, err
			}
			return payload, nil
		}
	}
	return nil, errors.New("signature verification failed")
}

// =====================================================================
// 補助関数
// =====================================================================

func atHash(accessToken string) string {
	digest := sha256.Sum256([]byte(accessToken))
	return base64.RawURLEncoding.EncodeToString(digest[:len(digest)/2])
}

func nowUnix() int64 { return time.Now().Unix() }

func randomBase64URL(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
