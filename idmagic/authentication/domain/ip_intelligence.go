package domain

import (
	"math"
	"time"
)

// IPIntelligence は、運用者が置いたデータから引いた IP の情報である。引けなかった値はゼロ値にする。
type IPIntelligence struct {
	// CountryCode は ISO 3166-1 alpha-2 の大文字のコード。
	CountryCode string
	ASN         uint32
	// Location は推定した位置。得られなければ nil である。
	Location *GeoLocation
	// Anonymous は、IP が Tor の出口、VPN、公開または住宅用のプロキシかどうか。
	Anonymous bool
}

// UserOrigin は、利用者の所在を表すとみなせる国、ASN、位置だけを残す。匿名の IP の値は出口の
// ものなので、すべて除く。
func (i IPIntelligence) UserOrigin() IPIntelligence {
	if i.Anonymous {
		return IPIntelligence{Anonymous: true}
	}
	return i
}

// GeoLocation は IP から推定した位置である。
type GeoLocation struct {
	Latitude  float64
	Longitude float64
	// AccuracyRadiusKm は推定の精度の半径。データが持たなければ 0 である。
	AccuracyRadiusKm float64
}

// Rounded は緯度と経度を、保存に使う 0.1 度の粗さに丸める。
func (l GeoLocation) Rounded() GeoLocation {
	l.Latitude = math.Round(l.Latitude*10) / 10
	l.Longitude = math.Round(l.Longitude*10) / 10
	return l
}

// SignInLocation は、完了したサインインの位置と時刻である。
type SignInLocation struct {
	GeoLocation
	At time.Time
}

// ありえない移動の閾値 (REQ-AUTHENTICATION-046)。
const (
	impossibleTravelMinDistanceKm = 500
	impossibleTravelSpeedKmPerH   = 1000
	earthRadiusKm                 = 6371
)

// impossibleTravel は、previous から now の current への移動が、旅客機でも間に合わないかを返す。
func impossibleTravel(previous SignInLocation, current GeoLocation, now time.Time) bool {
	distance := greatCircleKm(previous.GeoLocation, current) - previous.AccuracyRadiusKm - current.AccuracyRadiusKm
	if distance < impossibleTravelMinDistanceKm {
		return false
	}
	// 複数のサーバーの時計のずれで時刻が逆転しうるので、負の経過時間は 0 とみなす。
	elapsed := max(now.Sub(previous.At).Hours(), 0)
	return distance > impossibleTravelSpeedKmPerH*elapsed
}

// greatCircleKm は二点の大円距離を haversine の式で求める。
func greatCircleKm(a, b GeoLocation) float64 {
	radians := func(degrees float64) float64 { return degrees * math.Pi / 180 }
	sinLat := math.Sin(radians(b.Latitude-a.Latitude) / 2)
	sinLon := math.Sin(radians(b.Longitude-a.Longitude) / 2)
	h := sinLat*sinLat + math.Cos(radians(a.Latitude))*math.Cos(radians(b.Latitude))*sinLon*sinLon
	// 丸めの誤差で 1 をわずかに超えると Asin が NaN になる。
	return 2 * earthRadiusKm * math.Asin(math.Sqrt(min(h, 1)))
}
