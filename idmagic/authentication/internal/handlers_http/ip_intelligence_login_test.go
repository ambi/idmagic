package handlers_http_test

// 運用者が置いたデータによる信号、国コード、帰属を、MMDB と Tor の出口の一覧のファイルを読む本番の
// アダプターとともに、ログインと管理 API の経路で確かめる。

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/intelligence_file"
	"github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/testing_mmdb"
)

const ipDataSourcesPath = "/realms/default/api/admin/v1/ip-data-sources"

// 203.0.113.0/24 は日本、198.51.100.0/24 はブラジルにあり、198.51.100.9 だけが Tor の出口である。
func riskIntelligence(t *testing.T) *intelligence_file.Store {
	t.Helper()
	dir := t.TempDir()
	database, torExits := filepath.Join(dir, "city.mmdb"), filepath.Join(dir, "tor.txt")
	origin := func(country string, asn uint32, latitude, longitude float64) map[string]any {
		return map[string]any{
			"country": map[string]any{"iso_code": country}, "autonomous_system_number": asn,
			"location": map[string]any{"latitude": latitude, "longitude": longitude},
		}
	}
	for path, content := range map[string][]byte{
		database: testing_mmdb.Build(t, "DBIP-City-Lite", map[string]map[string]any{
			"203.0.113.0/24":  origin("JP", 64500, 35.7, 139.7),
			"198.51.100.0/24": origin("BR", 64501, -23.5, -46.6),
		}),
		torExits: []byte("198.51.100.9\n"),
	} {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store, err := intelligence_file.Open([]string{database}, torExits)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// at は、同じ端末が別の送信元から要求を送るようにする。
func (b *riskBrowser) at(ip string) *riskBrowser {
	client := *b.client
	client.Transport = forwardedFor{ip: ip, next: b.server.transport}
	return &riskBrowser{server: b.server, client: &client}
}

//spec:covers REQ-AUTHENTICATION-046: 同じ端末の短い間の遠い移動は medium になり、Tor の出口からのサインインは anonymous_ip だけを国の信号の代わりに出す。
//spec:covers REQ-AUTHENTICATION-048: 一覧は国コードを返し、位置とハッシュを返さない。
//spec:covers REQ-AUTHENTICATION-050: 侵害の確認の後は、直前の位置を失い、国と ASN は再び見慣れないものになる。
//spec:covers REQ-AUTHENTICATION-056: 認証の成功、失敗、リスクの検出のイベントは国コードを持つ。
//verify:operation ListRiskySignIns: 国コードを含む一覧の JSON 応答
func TestIPIntelligenceRaisesSignalsAndRecordsTheCountry(t *testing.T) {
	t.Parallel()
	server := newRiskServer(t, riskServerOptions{intelligence: riskIntelligence(t)})
	device := server.browserAt(t, "203.0.113.10")
	device.mustComplete(t)
	device.at("198.51.100.7").mustComplete(t)
	device.at("198.51.100.9").mustComplete(t)
	if status, _, _ := device.at("198.51.100.7").login(t, "wrong-password-1234"); status == http.StatusOK {
		t.Fatal("a wrong password must be refused")
	}

	detected := riskEvents[*authdomain.SignInRiskDetected](server)
	if len(detected) != 2 {
		t.Fatalf("detections = %d, want 2", len(detected))
	}
	if got := detected[0]; got.RiskLevel != "medium" || got.CountryCode != "BR" || !slices.Equal(got.RiskSignals, []string{
		"unfamiliar_network", "unfamiliar_country", "unfamiliar_asn", "impossible_travel",
	}) {
		t.Fatalf("detection from Brazil = %+v", got)
	}
	// ネットワークは直前の完了で見慣れている。出口の国と位置は判定に使わない。
	if got := detected[1]; got.RiskLevel != "medium" || got.CountryCode != "BR" || !slices.Equal(got.RiskSignals, []string{"anonymous_ip"}) {
		t.Fatalf("detection from the Tor exit = %+v", got)
	}
	countries := []string{}
	for _, event := range riskEvents[*authdomain.UserAuthenticated](server) {
		countries = append(countries, event.CountryCode)
	}
	if !slices.Equal(countries, []string{"JP", "BR", "BR"}) {
		t.Fatalf("UserAuthenticated countries = %v", countries)
	}
	if failed := riskEvents[*authdomain.AuthenticationFailed](server); len(failed) != 1 || failed[0].CountryCode != "BR" {
		t.Fatalf("AuthenticationFailed = %+v, want one from BR", failed)
	}

	admin := server.adminBrowser(t)
	status, rows, raw, _ := admin.list(t, server.url+riskySignInsPath)
	if status != http.StatusOK || len(rows) != 2 || rows[1].CountryCode != "BR" {
		t.Fatalf("list = %d %s, want the country of both sign-ins", status, raw)
	}
	for _, private := range []string{"latitude", "longitude", "hash", "asn_", "session_id"} {
		if strings.Contains(raw, private) {
			t.Errorf("list = %s, must not contain %q", raw, private)
		}
	}

	if status, _, body := admin.post(t, riskySignInsPath+"/"+rows[1].ID+"/confirm-compromised", nil); status != http.StatusOK {
		t.Fatalf("confirm compromised = %d %v", status, body)
	}
	device.at("203.0.113.10").mustComplete(t)
	// 確認したサインインの端末は見慣れた性質から外れている。攻撃者の位置からの移動とはみなさない。
	detected = riskEvents[*authdomain.SignInRiskDetected](server)
	if last := detected[len(detected)-1]; len(detected) != 3 || !slices.Equal(last.RiskSignals, []string{"unfamiliar_device"}) {
		t.Fatalf("detections after returning home = %d, last %+v, want only the forgotten device", len(detected), last)
	}
}

//spec:covers REQ-AUTHENTICATION-055: データを設定しない構成では、離れた国からのサインインでもこれまでの信号だけを出し、国コードを記録しない。
func TestSignInRiskWithoutIPIntelligenceIsUnchanged(t *testing.T) {
	t.Parallel()
	server := newRiskServer(t, riskServerOptions{})
	device := server.browserAt(t, "203.0.113.10")
	device.mustComplete(t)
	device.at("198.51.100.9").mustComplete(t)
	detected := riskEvents[*authdomain.SignInRiskDetected](server)
	if len(detected) != 1 || detected[0].RiskLevel != "low" || detected[0].CountryCode != "" ||
		!slices.Equal(detected[0].RiskSignals, []string{"unfamiliar_network"}) {
		t.Fatalf("detections = %+v, want only the unfamiliar network", detected)
	}
	for _, event := range riskEvents[*authdomain.UserAuthenticated](server) {
		if event.CountryCode != "" {
			t.Fatalf("UserAuthenticated = %+v, want no country", event)
		}
	}
}

func (b *riskBrowser) get(t *testing.T, path string) (int, string) {
	t.Helper()
	response, err := b.client.Get(b.server.url + path)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, strings.TrimSpace(string(raw))
}

//spec:covers REQ-AUTHENTICATION-058: 管理者には使っているデータの提供元を返し、データがなければ空の一覧を返し、管理者でない利用者とスコープのないトークンを拒否する。
//verify:operation ListIPDataSources: 提供元の JSON 応答と拒否
func TestListIPDataSources(t *testing.T) {
	t.Parallel()
	server := newRiskServer(t, riskServerOptions{intelligence: riskIntelligence(t)})
	if status, body := server.adminBrowser(t).get(t, ipDataSourcesPath); status != http.StatusOK ||
		body != `{"ip_data_sources":[{"name":"DB-IP","url":"https://db-ip.com"}]}` {
		t.Fatalf("sources = %d %s", status, body)
	}
	user := server.browserAt(t, "203.0.113.10")
	user.mustComplete(t)
	if status, body := user.get(t, ipDataSourcesPath); status != http.StatusForbidden || !strings.Contains(body, "error:access_denied") {
		t.Errorf("non-admin = %d %s, want 403 access_denied", status, body)
	}
	for scope, want := range map[string]int{"sessions:read": http.StatusOK, "users:read": http.StatusForbidden} {
		token := server.identities.IssueApiToken(riskTestAdminID, scope)
		if status, code := server.withToken(t, http.MethodGet, ipDataSourcesPath, token); status != want {
			t.Errorf("token with %s = %d %q, want %d", scope, status, code, want)
		}
	}

	unconfigured := newRiskServer(t, riskServerOptions{})
	if status, body := unconfigured.adminBrowser(t).get(t, ipDataSourcesPath); status != http.StatusOK || body != `{"ip_data_sources":[]}` {
		t.Fatalf("without data = %d %s, want an empty list", status, body)
	}
}
