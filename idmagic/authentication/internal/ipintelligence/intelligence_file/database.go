package intelligence_file

import (
	"fmt"
	"math"
	"net/netip"
	"strconv"
	"strings"

	"github.com/oschwald/maxminddb-golang/v2"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	ipintelligenceports "github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/ports"
)

// database は一つの MMDB である。
type database struct{ reader *maxminddb.Reader }

func parseDatabase(content []byte) (*database, error) {
	reader, err := maxminddb.OpenBytes(content)
	if err != nil {
		return nil, err
	}
	return &database{reader: reader}, nil
}

// lookup は addr のレコードを読む。欄の型は提供元によって違う (country が MaxMind では map、IPinfo では
// 国名の文字列) ので、構造体へ直接デコードせず、値ごとに読める形を選ぶ。
func (d *database) lookup(addr netip.Addr) (authdomain.IPIntelligence, error) {
	if addr.Is6() && d.reader.Metadata.IPVersion == 4 {
		return authdomain.IPIntelligence{}, nil
	}
	result := d.reader.Lookup(addr)
	if err := result.Err(); err != nil {
		return authdomain.IPIntelligence{}, err
	}
	if !result.Found() {
		return authdomain.IPIntelligence{}, nil
	}
	var fields map[string]any
	if err := result.Decode(&fields); err != nil {
		return authdomain.IPIntelligence{}, fmt.Errorf("decode record: %w", err)
	}
	return authdomain.IPIntelligence{
		CountryCode: countryCode(fields), ASN: asn(fields), Location: geoLocation(fields), Anonymous: anonymous(fields),
	}, nil
}

func countryCode(fields map[string]any) string {
	code, ok := object(fields, "country")["iso_code"].(string)
	if !ok {
		code, _ = fields["country_code"].(string)
	}
	if len(code) != 2 || strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return ""
	}
	return code
}

func asn(fields map[string]any) uint32 {
	if number, ok := number(fields["autonomous_system_number"]); ok && number > 0 && number <= math.MaxUint32 {
		return uint32(number)
	}
	text, _ := fields["asn"].(string)
	digits, ok := strings.CutPrefix(text, "AS")
	if !ok {
		return 0
	}
	number, err := strconv.ParseUint(digits, 10, 32)
	if err != nil {
		return 0
	}
	return uint32(number)
}

func geoLocation(fields map[string]any) *authdomain.GeoLocation {
	location := object(fields, "location")
	latitude, hasLatitude := number(location["latitude"])
	longitude, hasLongitude := number(location["longitude"])
	// 範囲の外の値と NaN は、距離の計算と保存を壊すので位置として扱わない。
	if !hasLatitude || !hasLongitude || !(math.Abs(latitude) <= 90) || !(math.Abs(longitude) <= 180) {
		return nil
	}
	out := authdomain.GeoLocation{Latitude: latitude, Longitude: longitude}
	if radius, ok := number(location["accuracy_radius"]); ok && radius > 0 && !math.IsInf(radius, 0) {
		out.AccuracyRadiusKm = radius
	}
	return &out
}

// anonymous は、匿名化の手段を示す欄だけを見る。is_anonymous と is_hosting_provider は、クラウドを出口に
// する企業のネットワークも含むので見ない。
func anonymous(fields map[string]any) bool {
	for _, flags := range []map[string]any{fields, object(fields, "traits")} {
		for _, name := range []string{"is_anonymous_vpn", "is_public_proxy", "is_residential_proxy", "is_tor_exit_node"} {
			if set, _ := flags[name].(bool); set {
				return true
			}
		}
	}
	return false
}

func object(fields map[string]any, name string) map[string]any {
	value, _ := fields[name].(map[string]any)
	return value
}

// number は、MMDB の数値の型のどれかを float64 で返す。
func number(value any) (float64, bool) {
	switch value := value.(type) {
	case float64:
		return value, true
	case float32:
		return float64(value), true
	case uint64:
		return float64(value), true
	case uint32:
		return float64(value), true
	case uint16:
		return float64(value), true
	case int32:
		return float64(value), true
	case int:
		return float64(value), true
	default:
		return 0, false
	}
}

// source は、データベースの種類の名前から提供元を返す。DB-IP の種類は
// "DBIP-ASN-Lite (compat=GeoLite2-ASN)" のようにほかの提供元の名前を含むので、先頭だけを比べる。
func (d *database) source() (ipintelligenceports.Source, bool) {
	kind := strings.ToLower(d.reader.Metadata.DatabaseType)
	for _, provider := range []struct {
		prefix string
		source ipintelligenceports.Source
	}{
		{"dbip", ipintelligenceports.Source{Name: "DB-IP", URL: "https://db-ip.com"}},
		{"ipinfo", ipintelligenceports.Source{Name: "IPinfo", URL: "https://ipinfo.io"}},
		{"geolite2", ipintelligenceports.Source{Name: "MaxMind", URL: "https://www.maxmind.com"}},
		{"geoip2", ipintelligenceports.Source{Name: "MaxMind", URL: "https://www.maxmind.com"}},
	} {
		if strings.HasPrefix(kind, provider.prefix) {
			return provider.source, true
		}
	}
	return ipintelligenceports.Source{}, false
}
