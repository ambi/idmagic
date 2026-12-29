package usecases

// セッションを作らないパスワード認証。対話のログインと WS-Trust の能動的な STS が同じ試行の制限、
// 照合、失敗の記録と集約、認証の失敗のイベントを使う (REQ-AUTHENTICATION-007、REQ-WSFEDERATION-004)。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	ipintelligenceports "github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/ports"
	authnports "github.com/ambi/idmagic/idmagic/authentication/internal/ports"
	userriskports "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/ports"
	userriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/usecases"
	passworddomain "github.com/ambi/idmagic/idmagic/authentication/password/domain"
	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
)

// LoginThrottleMetrics は、試行の制限の判定を指標へ記録する。
type LoginThrottleMetrics interface {
	RecordLoginThrottle(policy, outcome string)
}

// PasswordAuthentication は signinports.PasswordAuthenticator を実装する。
type PasswordAuthentication struct {
	UserRepo             userports.UserRepository
	PasswordHasher       passwordports.PasswordHasher
	PasswordDelegation   passwordports.PasswordDelegation
	SentinelPasswordHash string
	// LoginAttemptThrottle が nil なら試行の制限を数えない。
	LoginAttemptThrottle sessionports.LoginAttemptThrottle
	// AuthEventBucketStore が nil なら閾値を超えた失敗を集約せず、個別のイベントを残す。
	AuthEventBucketStore authnports.AuthEventBucketStore
	TenantSaltStore      auditports.TenantSaltStore
	Emit                 func(spec.DomainEvent)
	Metrics              LoginThrottleMetrics
	// BreachedPasswordChecker と UserRisk は、漏洩したパスワードでの認証の成功を利用者のリスクにする
	// (REQ-AUTHENTICATION-052)。照合器が nil なら検出しない。
	BreachedPasswordChecker passwordports.BreachedPasswordChecker
	UserRisk                userriskusecases.Deps
	// IPIntelligence は失敗のイベントの国コードを引く。nil なら省く。
	IPIntelligence ipintelligenceports.Intelligence
}

var _ signinports.PasswordAuthenticator = PasswordAuthentication{}

// AuthenticatePassword は、試行の制限、照合、有効性とポリシーの確認をこの順に行う。
//
// 失敗の記録に失敗したときは、拒否の理由とエラーの両方を返す。呼び出し側はエラーを返す前に、
// 確定した失敗として結果の指標を記録できる。
func (p PasswordAuthentication) AuthenticatePassword(
	ctx context.Context, in signinports.PasswordAttempt,
) (signinports.PasswordOutcome, error) {
	ctx, span := tracing.StartOperation(ctx, "authentication.password")
	outcome, err := p.authenticatePassword(ctx, in)
	span.End(err)
	return outcome, err
}

func (p PasswordAuthentication) authenticatePassword(
	ctx context.Context, in signinports.PasswordAttempt,
) (signinports.PasswordOutcome, error) {
	user, err := p.resolvePasswordUser(ctx, in)
	if err != nil {
		return signinports.PasswordOutcome{}, err
	}
	normalizedUsername := strings.ToLower(in.Username)
	if user != nil {
		normalizedUsername = strings.ToLower(user.PreferredUsername)
	}
	accountThrottle, err := p.acquireLoginThrottle(ctx, sessionports.LoginThrottleAccount, normalizedUsername)
	if err != nil {
		return signinports.PasswordOutcome{}, err
	}
	if !accountThrottle.Allowed {
		return throttled(accountThrottle), nil
	}
	var ipThrottle sessionports.LoginThrottleResult
	if in.ClientIP != "" {
		if ipThrottle, err = p.acquireLoginThrottle(ctx, sessionports.LoginThrottleIP, in.ClientIP); err != nil {
			return signinports.PasswordOutcome{}, err
		} else if !ipThrottle.Allowed {
			return throttled(ipThrottle), nil
		}
	}
	hashToVerify := p.SentinelPasswordHash
	if user != nil {
		hashToVerify = user.PasswordHash
	}
	verification := passwordports.PasswordVerification{}
	if in.Identifier != nil {
		verification.Delegated = true
		if delegate, ok := p.PasswordDelegation.(passwordports.IdentifierPasswordDelegation); ok && user != nil {
			verification, err = delegate.VerifyIdentifierPassword(ctx, user.ID, *in.Identifier, in.Username, in.Password)
			if !verification.Delegated {
				verification.Accepted = false
			}
			verification.Delegated = true
		}
	} else if user != nil && p.PasswordDelegation != nil {
		verification, err = p.PasswordDelegation.VerifyPassword(ctx, user.ID, in.Password)
	}
	if err != nil || verification.Unavailable {
		p.emitAuthenticationFailure(ctx, in, "invalid_credentials")
		return signinports.PasswordOutcome{Refusal: signinports.PasswordRefusalInvalidCredentials}, nil //nolint:nilerr // 配送障害とユーザーの存在を公開の応答で区別しない。
	}
	ok := false
	if verification.Delegated {
		ok = verification.Accepted
	} else if hashToVerify != "" {
		ok, err = p.PasswordHasher.Verify(in.Password, hashToVerify)
	}
	if user == nil || err != nil || !ok {
		refused := signinports.PasswordOutcome{Refusal: signinports.PasswordRefusalInvalidCredentials}
		aggregated, ferr := p.recordLoginFailure(ctx, normalizedUsername, in.ClientIP)
		if ferr != nil {
			return refused, ferr
		}
		// 閾値超過後は AuthenticationEventAggregated に集約し、個別行を出さない (爆発抑制)。
		if !aggregated {
			p.emitAuthenticationFailure(ctx, in, "invalid_credentials")
		}
		return refused, nil
	}
	if verification.Delegated {
		originalID := user.ID
		if in.Identifier != nil {
			user, err = p.resolvePasswordUser(ctx, in)
		} else {
			user, err = p.UserRepo.FindBySub(ctx, user.ID)
		}
		if err != nil {
			return signinports.PasswordOutcome{}, err
		}
		if user == nil || user.ID != originalID {
			return signinports.PasswordOutcome{Refusal: signinports.PasswordRefusalInvalidCredentials}, nil
		}
	}
	if !user.IsActive() {
		p.emitAuthenticationFailure(ctx, in, "account_disabled")
		return signinports.PasswordOutcome{Refusal: signinports.PasswordRefusalAccountDisabled}, nil
	}
	if result := passworddomain.ValidatePassword(in.Password); !verification.Delegated && !result.OK {
		return signinports.PasswordOutcome{Refusal: signinports.PasswordRefusalPasswordPolicy}, nil
	}
	if p.LoginAttemptThrottle != nil {
		if err := p.LoginAttemptThrottle.RecordSuccess(ctx, sessionports.LoginThrottleAccount, normalizedUsername); err != nil {
			return signinports.PasswordOutcome{}, err
		}
	}
	// 呼び出し元のポリシーの評価より前に記録し、漏洩したパスワードでの最初のサインインから規則を働かせる。
	// 照合はフェイルオープンだが、検出した漏洩を記録できなければ認証を成功させない。
	if p.BreachedPasswordChecker != nil && p.BreachedPasswordChecker.IsBreached(ctx, in.Password) {
		if err := p.UserRisk.RaiseToHigh(ctx, user.TenantID, user.ID, userriskports.LeakedCredentials, clock.Now()); err != nil {
			return signinports.PasswordOutcome{}, err
		}
	}
	return signinports.PasswordOutcome{
		User: user, PasswordChangeRequired: passwordChangeRequired(ctx, user),
		AccountRecentFailures: accountThrottle.RecentFailures, IPRecentFailures: ipThrottle.RecentFailures,
	}, nil
}

func (p PasswordAuthentication) resolvePasswordUser(ctx context.Context, in signinports.PasswordAttempt) (*userdomain.User, error) {
	tenantID := tenantports.TenantID(ctx)
	if in.Identifier != nil {
		return p.UserRepo.FindByLoginIdentifier(ctx, tenantID, in.Identifier.AttributeKey, in.Username)
	}
	return p.UserRepo.FindByUsername(ctx, tenantID, in.Username)
}

func throttled(result sessionports.LoginThrottleResult) signinports.PasswordOutcome {
	return signinports.PasswordOutcome{
		Refusal: signinports.PasswordRefusalThrottled, RetryAfterSeconds: result.RetryAfterSeconds,
	}
}

// passwordChangeRequired は、パスワードの期限切れか必須操作 update_password を、User を変えずに判定する。
func passwordChangeRequired(ctx context.Context, user *userdomain.User) bool {
	if slices.Contains(user.Lifecycle.RequiredActions, idmdomain.RequiredActionUpdatePassword) {
		return true
	}
	if user.PasswordHash == "" {
		return false
	}
	policy := passworddomain.PolicyForTenant(tenantports.Tenant(ctx))
	return passworddomain.PasswordExpired(policy, user.Lifecycle.PasswordChangedAt, clock.Now())
}

func (p PasswordAuthentication) emitAuthenticationFailure(ctx context.Context, in signinports.PasswordAttempt, reason string) {
	if p.Emit != nil {
		p.Emit(&authdomain.AuthenticationFailed{
			At: clock.Now(), TenantID: tenantports.TenantID(ctx), Username: in.Username, Reason: reason,
			IP: in.ClientIP, UserAgent: in.UserAgent,
			CountryCode: ipintelligenceports.Lookup(ctx, p.IPIntelligence, in.ClientIP).CountryCode,
		})
	}
}

func (p PasswordAuthentication) acquireLoginThrottle(
	ctx context.Context,
	kind sessionports.LoginThrottleKind,
	key string,
) (sessionports.LoginThrottleResult, error) {
	if p.LoginAttemptThrottle == nil {
		return sessionports.LoginThrottleResult{Allowed: true}, nil
	}
	result, err := p.LoginAttemptThrottle.TryAcquire(ctx, kind, key, clock.Now())
	if p.Metrics != nil {
		outcome := "allowed"
		switch {
		case err != nil:
			outcome = "store_unavailable"
		case !result.Allowed:
			outcome = "throttled"
		}
		p.Metrics.RecordLoginThrottle(string(kind), outcome)
	}
	return result, err
}

// recordLoginFailure は失敗を throttle に記録し、閾値超過 (Locked) の key については
// LoginThrottled を emit したうえで失敗を集約 bucket に積む。集約に切り替わった場合は
// aggregated=true を返し、呼び出し側は個別の AuthenticationFailed を抑制する
// (これが攻撃時の行爆発を止める要点)。
func (p PasswordAuthentication) recordLoginFailure(ctx context.Context, username, clientIP string) (bool, error) {
	if p.LoginAttemptThrottle == nil {
		return false, nil
	}
	now := clock.Now()
	aggregated := false
	for _, attempt := range []struct {
		kind sessionports.LoginThrottleKind
		key  string
	}{
		{sessionports.LoginThrottleAccount, username},
		{sessionports.LoginThrottleIP, clientIP},
	} {
		if attempt.key == "" {
			continue
		}
		result, err := p.LoginAttemptThrottle.RecordFailure(ctx, attempt.kind, attempt.key, now)
		if err != nil {
			return aggregated, err
		}
		if !result.Locked {
			continue
		}
		keyHash := p.correlationHash(ctx, attempt.key)
		if p.Emit != nil {
			p.Emit(&authdomain.LoginThrottled{
				At: now, TenantID: tenantports.TenantID(ctx), Kind: string(attempt.kind),
				KeyHash:           keyHash,
				RetryAfterSeconds: result.RetryAfterSeconds,
			})
		}
		if p.recordFailedLoginBucket(ctx, keyHash, now) {
			aggregated = true
		}
	}
	return aggregated, nil
}

// correlationHash は throttle / bucket の emit keyHash を tenant salt 付きで計算する。
// username / IP の相関検索属性と同じ単一ヘルパ (spec.SaltedHash) を共有し、
// tenant salt により cross-tenant で相関を集約しない。salt store が無い構成 (一部テスト) では
// unsalted SHA-256 にフォールバックする。
func (p PasswordAuthentication) correlationHash(ctx context.Context, value string) string {
	return throttleKeyHash(ctx, p.TenantSaltStore, value)
}

func throttleKeyHash(ctx context.Context, salts auditports.TenantSaltStore, value string) string {
	if salts != nil {
		if salt, err := salts.GetSalt(ctx); err == nil {
			return spec.SaltedHash(salt, value)
		}
	}
	return hashThrottleKey(value)
}

func hashThrottleKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// recordFailedLoginBucket は閾値超過後の失敗を 5 分窓の bucket に積み、その窓で最初の
// 記録だったときだけ AuthenticationEventAggregated を 1 件 emit する。bucket store が
// 無い構成では集約せず false を返し、呼び出し側は従来どおり個別イベントを残す。
func (p PasswordAuthentication) recordFailedLoginBucket(ctx context.Context, keyHash string, now time.Time) bool {
	if p.AuthEventBucketStore == nil {
		return false
	}
	result, err := p.AuthEventBucketStore.Record(
		ctx, authnports.AuthEventBucketFailedLogin, tenantports.TenantID(ctx), keyHash, now,
	)
	if err != nil {
		return false
	}
	if result.FirstInWindow && p.Emit != nil {
		bucket := result.Bucket
		p.Emit(&authdomain.AuthenticationEventAggregated{
			At: now, TenantID: bucket.TenantID, Kind: string(bucket.Kind),
			BucketKey: failedLoginBucketKey(bucket),
			KeyHash:   bucket.KeyHash, Count: bucket.Count,
			FirstSeen: bucket.FirstSeen, LastSeen: bucket.LastSeen,
			TopKeys: []string{bucket.KeyHash},
		})
	}
	return true
}

func failedLoginBucketKey(bucket authnports.AuthEventBucket) string {
	return string(bucket.Kind) + ":" + bucket.KeyHash + ":" +
		strconv.FormatInt(bucket.WindowStart.Unix(), 10)
}
