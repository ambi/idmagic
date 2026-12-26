package domain_test

import (
	"slices"
	"testing"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

// 緯度 1 度は、経度が同じなら半径 6,371 km の球の上でおよそ 111.2 km である。
func at(latitude, accuracyKm float64) authdomain.GeoLocation {
	return authdomain.GeoLocation{Latitude: latitude, Longitude: 139.7, AccuracyRadiusKm: accuracyKm}
}

var (
	london  = authdomain.GeoLocation{Latitude: 51.5074, Longitude: -0.1278}
	newYork = authdomain.GeoLocation{Latitude: 40.7128, Longitude: -74.006}
)

//spec:covers REQ-AUTHENTICATION-046: 国と ASN は種類ごとの履歴があるときだけ見慣れないとし、匿名の IP では国、ASN、移動の信号を出さず、距離と速度は閾値の両側で判定する。
func TestAssessSignInRiskFromIPIntelligence(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	// 見慣れた端末とネットワークからの、国、ASN、位置の分かるサインイン。
	known := func(change func(*authdomain.SignInRiskInput)) authdomain.SignInRiskInput {
		location := at(35, 0)
		in := authdomain.SignInRiskInput{
			HasFamiliarHistory: true, DeviceFamiliar: true, NetworkFamiliar: true,
			IP:                authdomain.IPIntelligence{CountryCode: "JP", ASN: 64500, Location: &location},
			HasCountryHistory: true, CountryFamiliar: true, HasASNHistory: true, ASNFamiliar: true, Now: now,
		}
		change(&in)
		return in
	}
	travelled := func(ago time.Duration, from, to authdomain.GeoLocation) authdomain.SignInRiskInput {
		return known(func(in *authdomain.SignInRiskInput) {
			in.IP.Location = &to
			in.LastLocation = &authdomain.SignInLocation{GeoLocation: from, At: now.Add(-ago)}
		})
	}
	for _, test := range []struct {
		name    string
		input   authdomain.SignInRiskInput
		level   policydomain.SignInRiskLevel
		signals []string
	}{
		{name: "見慣れた国と ASN", input: known(func(*authdomain.SignInRiskInput) {}), level: policydomain.SignInRiskNone},
		{
			name: "見慣れない国", input: known(func(in *authdomain.SignInRiskInput) { in.CountryFamiliar = false }),
			level: policydomain.SignInRiskLow, signals: []string{"unfamiliar_country"},
		},
		{
			name: "見慣れない ASN", input: known(func(in *authdomain.SignInRiskInput) { in.ASNFamiliar = false }),
			level: policydomain.SignInRiskLow, signals: []string{"unfamiliar_asn"},
		},
		{
			name: "見慣れた端末での、国もネットワークも違うサインインは低に留まる",
			input: known(func(in *authdomain.SignInRiskInput) {
				in.NetworkFamiliar, in.CountryFamiliar, in.ASNFamiliar = false, false, false
			}),
			level: policydomain.SignInRiskLow, signals: []string{"unfamiliar_network", "unfamiliar_country", "unfamiliar_asn"},
		},
		{
			name: "国と ASN の履歴がない",
			input: known(func(in *authdomain.SignInRiskInput) {
				in.HasCountryHistory, in.CountryFamiliar, in.HasASNHistory, in.ASNFamiliar = false, false, false, false
			}),
			level: policydomain.SignInRiskNone,
		},
		{
			name: "国と ASN が分からない",
			input: known(func(in *authdomain.SignInRiskInput) {
				in.IP, in.CountryFamiliar, in.ASNFamiliar = authdomain.IPIntelligence{}, false, false
			}),
			level: policydomain.SignInRiskNone,
		},
		{
			name: "匿名の IP",
			input: known(func(in *authdomain.SignInRiskInput) {
				in.IP.Anonymous, in.CountryFamiliar, in.ASNFamiliar = true, false, false
				in.LastLocation = &authdomain.SignInLocation{GeoLocation: at(-35, 0), At: now.Add(-time.Minute)}
			}),
			level: policydomain.SignInRiskMedium, signals: []string{"anonymous_ip"},
		},
		{
			name: "学習の対象でも匿名の IP は働く", input: authdomain.SignInRiskInput{IP: authdomain.IPIntelligence{Anonymous: true}},
			level: policydomain.SignInRiskMedium, signals: []string{"anonymous_ip"},
		},
		// 10 度は 1,112 km で、時速 1,000 km では 1 時間 6 分 43 秒かかる。
		{
			name: "1,112 km を 1 時間 6 分で移動", input: travelled(66*time.Minute, at(25, 0), at(35, 0)),
			level: policydomain.SignInRiskMedium, signals: []string{"impossible_travel"},
		},
		{name: "1,112 km を 1 時間 7 分で移動", input: travelled(67*time.Minute, at(25, 0), at(35, 0)), level: policydomain.SignInRiskNone},
		// 4.4 度は 489 km、4.5 度は 500.4 km。
		{name: "500 km 未満は直後でも判定しない", input: travelled(time.Second, at(30.6, 0), at(35, 0)), level: policydomain.SignInRiskNone},
		{
			name: "500 km 以上を直後に移動", input: travelled(time.Second, at(30.5, 0), at(35, 0)),
			level: policydomain.SignInRiskMedium, signals: []string{"impossible_travel"},
		},
		{
			name: "同じ時刻と逆転した時刻は経過 0 とみなす", input: travelled(-time.Hour, at(25, 0), at(35, 0)),
			level: policydomain.SignInRiskMedium, signals: []string{"impossible_travel"},
		},
		{name: "両方の精度の半径を引く", input: travelled(time.Second, at(25, 400), at(35, 300)), level: policydomain.SignInRiskNone},
		{
			name: "精度の半径を引いても遠い", input: travelled(time.Second, at(25, 300), at(35, 300)),
			level: policydomain.SignInRiskMedium, signals: []string{"impossible_travel"},
		},
		// ロンドンとニューヨークの大円距離はおよそ 5,570 km である。
		{
			name: "ロンドンからニューヨークへ 5 時間 30 分で移動", input: travelled(330*time.Minute, london, newYork),
			level: policydomain.SignInRiskMedium, signals: []string{"impossible_travel"},
		},
		{name: "ロンドンからニューヨークへ 5 時間 36 分で移動", input: travelled(336*time.Minute, london, newYork), level: policydomain.SignInRiskNone},
		{
			name:  "日付変更線をまたぐ近い移動",
			input: travelled(time.Second, authdomain.GeoLocation{Latitude: 0, Longitude: 179}, authdomain.GeoLocation{Latitude: 0, Longitude: -179}),
			level: policydomain.SignInRiskNone,
		},
		{
			name: "今の位置が分からない",
			input: known(func(in *authdomain.SignInRiskInput) {
				in.IP.Location = nil
				in.LastLocation = &authdomain.SignInLocation{GeoLocation: at(-35, 0), At: now}
			}),
			level: policydomain.SignInRiskNone,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := authdomain.AssessSignInRisk(test.input)
			if got.Level != test.level || !slices.Equal(got.Signals, test.signals) {
				t.Fatalf("risk = %s %v, want %s %v", got.Level, got.Signals, test.level, test.signals)
			}
		})
	}
}

//spec:covers REQ-AUTHENTICATION-057: 位置は 0.1 度に丸め、精度の半径は変えない。
func TestGeoLocationRounded(t *testing.T) {
	got := authdomain.GeoLocation{Latitude: 35.6895, Longitude: -139.6517, AccuracyRadiusKm: 12}.Rounded()
	if got != (authdomain.GeoLocation{Latitude: 35.7, Longitude: -139.7, AccuracyRadiusKm: 12}) {
		t.Fatalf("Rounded = %+v", got)
	}
}
