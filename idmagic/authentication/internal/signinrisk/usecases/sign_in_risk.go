// Package usecases は一次認証の時点のサインインのリスクの算出と、サインインの完了の時点の
// 見慣れた性質の記録を編成する (REQ-AUTHENTICATION-046)。信号から水準を決める計算は
// authentication/domain の AssessSignInRisk が持ち、ここは入力を集めて作用を起こす。
package usecases

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

// FamiliarPropertyRetention は見慣れた性質を見慣れたものとして扱う期間である。
const FamiliarPropertyRetention = 90 * 24 * time.Hour

// FamiliarPropertyLimit は種類ごとに残す見慣れた性質の件数である。
const FamiliarPropertyLimit = 50

// Deps はリスクの算出と記録の依存。Repo が nil の構成ではリスクを算出しない。
type Deps struct {
	Repo signinriskports.Repository
	// SaltStore は性質のハッシュのテナントごとのソルト。nil ならソルト無しの SHA-256 にする
	// (セキュリティ通知の端末のハッシュと同じ扱い)。
	SaltStore auditports.TenantSaltStore
	Emit      func(spec.DomainEvent)
}

// Attempt は一次認証に成功した一回の試行の事実である。
type Attempt struct {
	TenantID  string
	UserID    string
	DeviceID  string
	ClientIP  string
	UserAgent string
	// IP は ClientIP の国、ASN、位置、匿名性。データを設定しない構成ではゼロ値である。
	IP authdomain.IPIntelligence
	// 失敗の回数はパスワードの一次認証だけが持つ。
	AccountRecentFailures int
	IPRecentFailures      int
}

// Enabled はリスクを算出する構成かを返す。
func (d Deps) Enabled() bool { return d.Repo != nil }

// Assess は見慣れた性質と直前の位置を照合し、リスクを算出する。照合かソルトの読み出しに失敗したら
// エラーを返し、呼び出し元はログインを拒否する。
func (d Deps) Assess(ctx context.Context, attempt Attempt, now time.Time) (authdomain.SignInRisk, error) {
	hashes, err := d.hashes(ctx, attempt)
	if err != nil {
		return authdomain.SignInRisk{}, err
	}
	since := now.Add(-FamiliarPropertyRetention)
	familiarity, err := d.Repo.Familiarity(ctx, attempt.TenantID, attempt.UserID, hashes, since)
	if err != nil {
		return authdomain.SignInRisk{}, err
	}
	var last *authdomain.SignInLocation
	if attempt.IP.UserOrigin().Location != nil {
		if last, err = d.Repo.LastLocation(ctx, attempt.TenantID, attempt.UserID, since); err != nil {
			return authdomain.SignInRisk{}, err
		}
	}
	return authdomain.AssessSignInRisk(authdomain.SignInRiskInput{
		HasFamiliarHistory:    familiarity.HasHistory,
		DeviceFamiliar:        familiarity.DeviceFamiliar,
		NetworkFamiliar:       familiarity.NetworkFamiliar,
		AccountRecentFailures: attempt.AccountRecentFailures,
		IPRecentFailures:      attempt.IPRecentFailures,
		IP:                    attempt.IP,
		HasCountryHistory:     familiarity.HasCountryHistory,
		CountryFamiliar:       familiarity.CountryFamiliar,
		HasASNHistory:         familiarity.HasASNHistory,
		ASNFamiliar:           familiarity.ASNFamiliar,
		LastLocation:          last,
		Now:                   now,
	}), nil
}

// Detected は水準が none でないリスクを、セッションを作った後に SignInRiskDetected として残し、
// 管理者が確認する記録にする (REQ-AUTHENTICATION-047)。一次認証はすでに成功しているので、記録の
// 失敗はログに残して応答を変えない。
func (d Deps) Detected(ctx context.Context, attempt Attempt, sessionID string, risk authdomain.SignInRisk, now time.Time) {
	if risk.Level == policydomain.SignInRiskNone || risk.Level == "" {
		return
	}
	if d.Emit != nil {
		d.Emit(&authdomain.SignInRiskDetected{
			At: now, TenantID: attempt.TenantID, UserID: attempt.UserID, SessionID: sessionID,
			RiskLevel: string(risk.Level), RiskSignals: risk.Signals,
			IP: attempt.ClientIP, CountryCode: attempt.IP.CountryCode, UserAgent: attempt.UserAgent,
		})
	}
	if !d.Enabled() {
		return
	}
	if err := d.record(ctx, attempt, sessionID, risk, now); err != nil {
		logging.Error(ctx, "risky sign-in was not recorded", "user_id", attempt.UserID, "error", err)
	}
}

func (d Deps) record(ctx context.Context, attempt Attempt, sessionID string, risk authdomain.SignInRisk, now time.Time) error {
	id, err := spec.NewUUIDv4()
	if err != nil {
		return err
	}
	hashes, err := d.hashes(ctx, attempt)
	if err != nil {
		return err
	}
	return d.Repo.Record(ctx, signinriskports.RiskySignIn{
		ID: id, TenantID: attempt.TenantID, UserID: attempt.UserID, SessionID: sessionID, DetectedAt: now,
		RiskLevel: string(risk.Level), RiskSignals: risk.Signals, IP: attempt.ClientIP, CountryCode: attempt.IP.CountryCode,
		// PostgreSQL は不正な UTF-8 を拒否する。User-Agent は要求の送り主が選ぶので、そのまま渡すと、
		// 不正なバイトを送るだけで一覧に載らずに済んでしまう。
		UserAgent: strings.ToValidUTF8(attempt.UserAgent, "\uFFFD"),
		Hashes:    hashes, State: signinriskports.Unreviewed,
	})
}

// RememberCompletion はサインインの完了の時点で、端末、ネットワーク、国、ASN を見慣れた性質として
// 記録し、位置を直前の位置にする。サインインはすでに成功しているので、失敗はログに残して応答を
// 変えない。次のサインインではその性質が見慣れない側へ倒れる。
func (d Deps) RememberCompletion(ctx context.Context, attempt Attempt, now time.Time) {
	if !d.Enabled() {
		return
	}
	hashes, err := d.hashes(ctx, attempt)
	if err == nil {
		err = d.Repo.Remember(ctx, attempt.TenantID, attempt.UserID,
			hashes.Properties(), now, FamiliarPropertyLimit)
	}
	if err != nil {
		logging.Error(ctx, "familiar sign-in properties were not recorded", "user_id", attempt.UserID, "error", err)
	}
	location := attempt.IP.UserOrigin().Location
	if location == nil {
		return
	}
	if err := d.Repo.RememberLocation(ctx, attempt.TenantID, attempt.UserID,
		authdomain.SignInLocation{GeoLocation: location.Rounded(), At: now}); err != nil {
		logging.Error(ctx, "last sign-in location was not recorded", "user_id", attempt.UserID, "error", err)
	}
}

// hashes は端末の識別子、ネットワークの接頭辞、国、ASN をテナントのソルト付きでハッシュにする。
// 値を得られなければ、その性質は空にする。匿名の IP の国と ASN は利用者のものではないので空にする。
func (d Deps) hashes(ctx context.Context, attempt Attempt) (signinriskports.PropertyHashes, error) {
	var salt []byte
	if d.SaltStore != nil {
		var err error
		if salt, err = d.SaltStore.GetSalt(ctx); err != nil {
			return signinriskports.PropertyHashes{}, err
		}
	}
	hash := func(kind, value string) string {
		if value == "" {
			return ""
		}
		if len(salt) > 0 {
			return spec.SaltedHash(salt, kind+":"+value)
		}
		sum := sha256.Sum256([]byte(kind + ":" + value))
		return hex.EncodeToString(sum[:])
	}
	network, _ := authdomain.NetworkPrefix(attempt.ClientIP)
	origin := attempt.IP.UserOrigin()
	asn := ""
	if origin.ASN != 0 {
		asn = strconv.FormatUint(uint64(origin.ASN), 10)
	}
	return signinriskports.PropertyHashes{
		Device: hash("device", attempt.DeviceID), Network: hash("network", network),
		Country: hash("country", origin.CountryCode), ASN: hash("asn", asn),
	}, nil
}
