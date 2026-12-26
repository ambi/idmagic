package intelligence_file_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/intelligence_file"
	ipintelligenceports "github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/ports"
	"github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/testing_mmdb"
)

type record = map[string]any

// write は path を置き換え、読み直しが変化を見分けられるよう、更新時刻を呼び出しごとに進める。
func write(t *testing.T, path string, content []byte, modTime time.Time) string {
	t.Helper()
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
	return path
}

func cityRecord(country string) record {
	return record{
		"country":  record{"iso_code": country},
		"location": record{"latitude": 35.5, "longitude": -139.25, "accuracy_radius": uint32(20)},
	}
}

func open(t *testing.T, databases []string, torExits string) *intelligence_file.Store {
	t.Helper()
	store, err := intelligence_file.Open(databases, torExits)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return store
}

func wantIntelligence(t *testing.T, got, want authdomain.IPIntelligence) {
	t.Helper()
	sameLocation := (got.Location == nil) == (want.Location == nil) && (got.Location == nil || *got.Location == *want.Location)
	if got.CountryCode != want.CountryCode || got.ASN != want.ASN || got.Anonymous != want.Anonymous || !sameLocation {
		t.Fatalf("intelligence = %+v (location %+v), want %+v (location %+v)", got, got.Location, want, want.Location)
	}
}

//spec:covers REQ-AUTHENTICATION-055: 提供元ごとの欄から国、ASN、位置、匿名の IP を読み、先に書いたファイルの値を優先し、誤った値と載っていない IP では欠けたままにする。
func TestLookupReadsEachProvidersFields(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	databases := []string{
		write(t, filepath.Join(dir, "city"), testing_mmdb.Build(t, "GeoLite2-City", map[string]map[string]any{
			"203.0.113.0/24":     cityRecord("JP"),
			"2001:db8:1::/48":    cityRecord("DE"),
			"198.51.100.0/25":    {"country": record{"iso_code": "jp"}, "location": record{"latitude": 91.0, "longitude": 0.0}},
			"198.51.100.128/25":  {"location": record{"latitude": 1.0, "longitude": 2.0}},
			"192.0.2.0/24":       {"traits": record{"is_anonymous_vpn": true}},
			"2001:db8:cafe::/48": {"is_anonymous": true, "is_hosting_provider": true},
		}), now),
		write(t, filepath.Join(dir, "asn"), testing_mmdb.Build(t, "GeoLite2-ASN", map[string]map[string]any{
			"203.0.113.0/24": {"autonomous_system_number": uint32(64500)},
		}), now),
		write(t, filepath.Join(dir, "lite"), testing_mmdb.Build(t, "ipinfo generic_lite.mmdb", map[string]map[string]any{
			"203.0.113.0/24":    {"country": "Canada", "country_code": "CA", "asn": "AS64501"},
			"198.51.100.128/25": {"country": "Canada", "country_code": "CA", "asn": "AS64501"},
			"192.0.2.0/24":      {"asn": "64501", "is_tor_exit_node": false},
		}), now),
	}
	torExits := write(t, filepath.Join(dir, "tor"), []byte("# comment\n\n 198.51.100.9 \r\n2001:db8:1::9\n"), now)
	store := open(t, databases, torExits)

	located := &authdomain.GeoLocation{Latitude: 35.5, Longitude: -139.25, AccuracyRadiusKm: 20}
	for _, test := range []struct {
		ip   string
		want authdomain.IPIntelligence
	}{
		{"203.0.113.7", authdomain.IPIntelligence{CountryCode: "JP", ASN: 64500, Location: located}},
		{" ::ffff:203.0.113.7 ", authdomain.IPIntelligence{CountryCode: "JP", ASN: 64500, Location: located}},
		{"2001:db8:1::1", authdomain.IPIntelligence{CountryCode: "DE", Location: located}},
		{"2001:db8:1::9", authdomain.IPIntelligence{CountryCode: "DE", Location: located, Anonymous: true}},
		{"198.51.100.200", authdomain.IPIntelligence{
			CountryCode: "CA", ASN: 64501, Location: &authdomain.GeoLocation{Latitude: 1, Longitude: 2},
		}},
		{"198.51.100.1", authdomain.IPIntelligence{}},
		{"198.51.100.9", authdomain.IPIntelligence{Anonymous: true}},
		{"192.0.2.1", authdomain.IPIntelligence{Anonymous: true}},
		{"2001:db8:cafe::1", authdomain.IPIntelligence{}},
		{"10.0.0.1", authdomain.IPIntelligence{}},
		{"", authdomain.IPIntelligence{}},
	} {
		t.Run(test.ip, func(t *testing.T) {
			wantIntelligence(t, store.Lookup(context.Background(), test.ip), test.want)
		})
	}
}

//spec:covers REQ-AUTHENTICATION-055: 一つでもファイルを開けなければ、すべての誤ったファイルのパスを示して失敗する。
func TestOpenRefusesUnreadableFiles(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	good := write(t, filepath.Join(dir, "good"), testing_mmdb.Build(t, "GeoLite2-City", map[string]map[string]any{"203.0.113.0/24": cityRecord("JP")}), now)
	missing := filepath.Join(dir, "missing")
	broken := write(t, filepath.Join(dir, "broken"), []byte("<html>rate limited</html>"), now)
	if _, err := intelligence_file.Open([]string{good, missing, dir, broken}, ""); err == nil ||
		!strings.Contains(err.Error(), missing) || !strings.Contains(err.Error(), broken) || strings.Contains(err.Error(), good) {
		t.Fatalf("Open = %v, want every unreadable path", err)
	}
	for content, reason := range map[string]string{
		"<html>rate limited</html>": "line 1 ", "": "no IP address", "# none\n": "no IP address", "203.0.113.1\n203.0.113\n": "line 2 ",
	} {
		list := write(t, filepath.Join(dir, "tor"), []byte(content), now)
		if _, err := intelligence_file.Open(nil, list); err == nil || !strings.Contains(err.Error(), list) || !strings.Contains(err.Error(), reason) {
			t.Errorf("%q: Open = %v, want a failure naming the list and %q", content, err, reason)
		}
	}
}

//spec:covers REQ-AUTHENTICATION-055: 変わったファイルを読み直し、壊れた更新と消えたファイルでは直前のデータを使い続け、直れば読み直す。
func TestReloadKeepsThePreviousDataOnFailure(t *testing.T) {
	ctx := context.Background()
	dir, start := t.TempDir(), time.Now().Add(-time.Hour)
	path, list := filepath.Join(dir, "city"), filepath.Join(dir, "tor")
	city := func(country string) []byte {
		return testing_mmdb.Build(t, "GeoLite2-City", map[string]map[string]any{"203.0.113.0/24": cityRecord(country)})
	}
	write(t, path, city("JP"), start)
	write(t, list, []byte("203.0.113.1\n"), start)
	store := open(t, []string{path}, list)
	want := func(step, country string, anonymous bool) {
		t.Helper()
		store.Reload(ctx)
		if got := store.Lookup(ctx, "203.0.113.2"); got.CountryCode != country || got.Anonymous != anonymous {
			t.Fatalf("%s = %+v, want %s, anonymous %t", step, got, country, anonymous)
		}
	}
	want("unchanged", "JP", false)
	// 一方の更新が壊れていても、もう一方の更新は取り込む。
	write(t, path, city("BR")[:200], start.Add(time.Minute))
	write(t, list, []byte("203.0.113.2\n"), start.Add(time.Minute))
	want("truncated database", "JP", true)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	want("missing database", "JP", true)
	write(t, path, city("BR"), start.Add(2*time.Minute))
	write(t, list, nil, start.Add(2*time.Minute))
	want("repaired database and empty list", "BR", true)
}

//spec:covers REQ-AUTHENTICATION-055: 監視は間隔ごとに読み直し、終了の指示で止まる。
func TestWatchReloadsPeriodically(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tor")
	write(t, path, []byte("203.0.113.1\n"), time.Now().Add(-time.Hour))
	store := open(t, nil, path)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { store.Watch(ctx, time.Minute); close(done) }()
		write(t, path, []byte("203.0.113.2\n"), time.Now())
		time.Sleep(time.Minute + time.Second)
		synctest.Wait()
		if !store.Lookup(ctx, "203.0.113.2").Anonymous {
			t.Error("the watcher must load the replaced list")
		}
		cancel()
		<-done
	})
}

//spec:covers REQ-AUTHENTICATION-058: 提供元は種類の名前の先頭から決め、同じ提供元を一度だけ、名前の順に返し、分からない種類を除く。
func TestSourcesNamesEachProviderOnce(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	var databases []string
	for i, kind := range []string{
		"ipinfo generic_lite.mmdb", "GeoLite2-City", "GeoIP2-Anonymous-IP", "DBIP-ASN-Lite (compat=GeoLite2-ASN)", "In-house",
	} {
		databases = append(databases, write(t, filepath.Join(dir, string(rune('a'+i))),
			testing_mmdb.Build(t, kind, map[string]map[string]any{"203.0.113.0/24": {}}), now))
	}
	want := []ipintelligenceports.Source{
		{Name: "DB-IP", URL: "https://db-ip.com"},
		{Name: "IPinfo", URL: "https://ipinfo.io"},
		{Name: "MaxMind", URL: "https://www.maxmind.com"},
	}
	if got := open(t, databases, "").Sources(); !slices.Equal(got, want) {
		t.Fatalf("Sources = %+v, want %+v", got, want)
	}
	if got := open(t, databases[4:], "").Sources(); got == nil || len(got) != 0 {
		t.Fatalf("Sources = %#v, want an empty list", got)
	}
}
