package domain

import (
	"net/netip"
	"strings"
	"time"

	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

// サインインのリスクの信号の名前。監査イベントと TypeSpec の SignInRiskSignal と同じ値である。
const (
	SignalUnfamiliarDevice    = "unfamiliar_device"
	SignalUnfamiliarNetwork   = "unfamiliar_network"
	SignalAccountFailureBurst = "account_failure_burst"
	SignalIPFailureBurst      = "ip_failure_burst"
	SignalUnfamiliarCountry   = "unfamiliar_country"
	SignalUnfamiliarASN       = "unfamiliar_asn"
	SignalImpossibleTravel    = "impossible_travel"
	SignalAnonymousIP         = "anonymous_ip"
)

// 失敗の集中の閾値。ログインの抑制 (アカウントは 10 回、IP は 30 回) に達する前の
// 総当たりとパスワードスプレーが成功した場合を捉える。
const (
	AccountFailureBurstThreshold = 5
	IPFailureBurstThreshold      = 10
)

// SignInRiskInput は一次認証の時点でユースケースが集めた事実である。
// 見慣れた性質の照合とハッシュはユースケースが行い、ここでは結果だけを読む。
type SignInRiskInput struct {
	// HasFamiliarHistory は User が見慣れた性質を一件でも持つか。持たない User は学習の対象で、
	// unfamiliar_* を出さない。
	HasFamiliarHistory bool
	DeviceFamiliar     bool
	NetworkFamiliar    bool
	// 失敗の回数は抑制の窓の中の値。パスワード以外の一次認証では 0 にする。
	AccountRecentFailures int
	IPRecentFailures      int
	// IP は要求元の IP の情報。データを設定しない構成ではゼロ値である。
	IP IPIntelligence
	// HasCountryHistory と HasASNHistory は、User がその種類の見慣れた性質を一件でも持つか。
	// データを後から設定した User に unfamiliar_* を出さないため、HasFamiliarHistory とは別に見る。
	HasCountryHistory bool
	CountryFamiliar   bool
	HasASNHistory     bool
	ASNFamiliar       bool
	// LastLocation は最後に完了したサインインの位置。なければ nil である。
	LastLocation *SignInLocation
	// Now は一次認証の時刻。直前の位置からの経過時間を求める。
	Now time.Time
}

// SignInRisk は算出したリスクの水準と、その根拠の信号である。
type SignInRisk struct {
	Level   policydomain.SignInRiskLevel
	Signals []string
}

// AssessSignInRisk は信号の水準の最大を水準にする。見慣れない端末とネットワークがそろえば medium に上げる。
func AssessSignInRisk(in SignInRiskInput) SignInRisk {
	risk := SignInRisk{Level: policydomain.SignInRiskNone}
	atLeast := func(level policydomain.SignInRiskLevel) {
		if !risk.Level.AtLeast(level) {
			risk.Level = level
		}
	}
	raise := func(signal string, level policydomain.SignInRiskLevel) {
		risk.Signals = append(risk.Signals, signal)
		atLeast(level)
	}
	if in.HasFamiliarHistory {
		if !in.DeviceFamiliar {
			raise(SignalUnfamiliarDevice, policydomain.SignInRiskLow)
		}
		if !in.NetworkFamiliar {
			raise(SignalUnfamiliarNetwork, policydomain.SignInRiskLow)
		}
		// 新しい信号ではなく、二つの信号の組み合わせによる水準の引き上げである。
		if !in.DeviceFamiliar && !in.NetworkFamiliar {
			atLeast(policydomain.SignInRiskMedium)
		}
	}
	if in.AccountRecentFailures >= AccountFailureBurstThreshold {
		raise(SignalAccountFailureBurst, policydomain.SignInRiskMedium)
	}
	if in.IPRecentFailures >= IPFailureBurstThreshold {
		raise(SignalIPFailureBurst, policydomain.SignInRiskHigh)
	}
	origin := in.IP.UserOrigin()
	if origin.CountryCode != "" && in.HasCountryHistory && !in.CountryFamiliar {
		raise(SignalUnfamiliarCountry, policydomain.SignInRiskLow)
	}
	if origin.ASN != 0 && in.HasASNHistory && !in.ASNFamiliar {
		raise(SignalUnfamiliarASN, policydomain.SignInRiskLow)
	}
	if origin.Location != nil && in.LastLocation != nil && impossibleTravel(*in.LastLocation, *origin.Location, in.Now) {
		raise(SignalImpossibleTravel, policydomain.SignInRiskMedium)
	}
	if in.IP.Anonymous {
		raise(SignalAnonymousIP, policydomain.SignInRiskMedium)
	}
	return risk
}

// NetworkPrefix は IP をネットワークの接頭辞 (IPv4 は /24、IPv6 は /48) にする。IPv4 射影の
// IPv6 は IPv4 として扱う。読めない値とゾーン付きのアドレスでは ok=false を返す。
func NetworkPrefix(ip string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil || addr.Zone() != "" {
		return "", false
	}
	addr = addr.Unmap()
	bits := 48
	if addr.Is4() {
		bits = 24
	}
	prefix, err := addr.Prefix(bits)
	if err != nil {
		return "", false
	}
	return prefix.String(), true
}
