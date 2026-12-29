//go:build openldap

package server_http_test

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/go-ldap/ldap/v3"

	"github.com/ambi/idmagic/idmagic/directoryconnector"
	"github.com/ambi/idmagic/idmagic/directoryconnector/testing_openldap"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// 正式な入口 Main の登録と同期が、OpenLDAP の利用者を IdMagic の正式なルーターの Connector API へ送り、
// LDAP 上の名前の変更を次の差分の同期で同じ User に反映することを確かめる。
//
//spec:covers REQ-DIRECTORYCONNECTOR-001, REQ-DIRECTORYCONNECTOR-003, REQ-DIRECTORYCONNECTOR-004, REQ-DIRECTORYCONNECTOR-005, REQ-DIRECTORYCONNECTOR-006, REQ-DIRECTORYCONNECTOR-009: 確認は送らずに件数を示し、標準入力のトークンで登録し、初回は full で全員と選んだグループを作り、2 回目は incremental で名前と属性の変更を同じ User へ、グループの名前と直接のメンバーの変更を同じ Group へ反映する。
//spec:covers REQ-DIRECTORYCONNECTOR-010, REQ-SOURCING-016, REQ-SOURCING-030: 置換規則の追加、変更、削除を完全再同期で同じ User と Group の名前に反映し、割り当てと所属を保つ。名前が衝突した項目を username_conflict として報告し、衝突先の User を変えず残りの項目を同期する。
func TestDirectoryConnectorSyncsOpenLDAPUsers(t *testing.T) {
	directory := testing_openldap.Start(t)
	directory.AddPerson(t, "alice", "Alice", "alice@example.test")
	directory.AddPerson(t, "bob", "Bob", "bob@example.test")
	// 範囲外の識別名は Sourcing へ送らない。groupOfNames は空にできないので、範囲外のメンバーで値を保つ。
	outside := "uid=carol,ou=elsewhere,dc=example,dc=test"
	directory.AddGroup(t, "sales", "uid=alice,"+testing_openldap.PeopleDN, outside)

	stack := testing_stack.New(t, testing_stack.WithAuthorizationCodeFlow(), testing_stack.WithTokenIssuance(), testing_stack.WithSCIM(), testing_stack.WithApplicationApi())
	idmagic := httptest.NewTLSServer(stack.Echo)
	t.Cleanup(idmagic.Close)
	token := createOpenLDAPConnector(t, stack)

	dir := t.TempDir()
	write := func(name string, content []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	config := write("config.yaml", fmt.Appendf(nil, `idmagic:
  realm_url: %s/realms/default
  ca_file: %s
state_dir: %s
ldap:
  url: %s
  ca_file: %s
  server_name: %s
  dialect: openldap
  bind_dn: %s
  bind_password_file: %s
  base_dns: ["%s"]
  group_filter: (objectClass=groupOfNames)
  page_size: 1
`, idmagic.URL, write("idmagic-ca.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: idmagic.Certificate().Raw})),
		filepath.Join(dir, "state"), directory.LDAPSURL, write("ldap-ca.pem", directory.CA), testing_openldap.ServerName,
		testing_openldap.AdminDN, write("bind-password", []byte(testing_openldap.AdminPassword+"\n")), testing_openldap.PeopleDN))

	main := func(stdin string, args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := directoryconnector.Main(t.Context(), append(args, "-config", config), strings.NewReader(stdin), &stdout, &stderr); code != 0 {
			t.Fatalf("%v: code=%d stdout=%s stderr=%s", args, code, stdout.String(), stderr.String())
		}
		if strings.Contains(stderr.String(), testing_openldap.AdminPassword) || strings.Contains(stderr.String(), token) {
			t.Fatalf("%v: stderr leaks a secret: %s", args, stderr.String())
		}
		return stderr.String()
	}
	var checked bytes.Buffer
	if code := directoryconnector.Main(t.Context(), []string{"check", "-config", config}, strings.NewReader(""), &checked, io.Discard); code != 0 ||
		!strings.Contains(checked.String(), "2 users and 1 groups would be sent, 0 entries would be skipped") {
		t.Fatalf("check: code=%d stdout=%s", code, checked.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "state", "cursor.json")); !os.IsNotExist(err) {
		t.Fatalf("check wrote the cursor: %v", err)
	}
	configBytes, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	untrusted := write("untrusted.yaml", bytes.Replace(configBytes, []byte(filepath.Join(dir, "ldap-ca.pem")), []byte(filepath.Join(dir, "idmagic-ca.pem")), 1))
	var refused bytes.Buffer
	if code := directoryconnector.Main(t.Context(), []string{"check", "-config", untrusted}, strings.NewReader(""), io.Discard, &refused); code == 0 ||
		!strings.Contains(refused.String(), "certificate") {
		t.Fatalf("check with another ca: code=%d stderr=%s", code, refused.String())
	}
	main(token+"\n", "enroll")
	if log := main("", "run", "-once"); !strings.Contains(log, `"mode":"full"`) || !strings.Contains(log, `"items":3`) {
		t.Fatalf("first sync log = %s", log)
	}
	alice := findDirectoryUser(t, stack, "alice")
	bob := findDirectoryUser(t, stack, "bob")
	if alice.Email != "alice@example.test" || bob == nil {
		t.Fatalf("alice = %+v", alice)
	}
	if group, members := findDirectoryGroup(t, stack); group == nil || group.Name != "sales" || !group.UpstreamManaged || !slices.Equal(members, []string{alice.ID}) {
		t.Fatalf("group = %+v members = %v, want the upstream managed sales with alice only", group, members)
	}

	directory.Do(t, func(conn *ldap.Conn) error {
		rename := ldap.NewModifyDNRequest("uid=alice,"+testing_openldap.PeopleDN, "uid=alice2", true, "")
		if err := conn.ModifyDN(rename); err != nil {
			return err
		}
		modify := ldap.NewModifyRequest("uid=bob,"+testing_openldap.PeopleDN, nil)
		modify.Replace("mail", []string{"robert@example.test"})
		if err := conn.Modify(modify); err != nil {
			return err
		}
		members := ldap.NewModifyRequest("cn=sales,"+testing_openldap.PeopleDN, nil)
		members.Replace("member", []string{"uid=bob," + testing_openldap.PeopleDN, outside})
		if err := conn.Modify(members); err != nil {
			return err
		}
		return conn.ModifyDN(ldap.NewModifyDNRequest("cn=sales,"+testing_openldap.PeopleDN, "cn=sales-team", true, ""))
	})
	if log := main("", "run", "-once"); !strings.Contains(log, `"mode":"incremental"`) {
		t.Fatalf("second sync log = %s", log)
	}
	renamed := findDirectoryUser(t, stack, "alice2")
	if renamed == nil || renamed.ID != alice.ID {
		t.Fatalf("renamed = %+v, want the same user %s", renamed, alice.ID)
	}
	if old := findDirectoryUser(t, stack, "alice"); old != nil {
		t.Fatalf("the old username still resolves to %+v", old)
	}
	if bob := findDirectoryUser(t, stack, "bob"); bob == nil || bob.Email != "robert@example.test" {
		t.Fatalf("bob = %+v", bob)
	}
	if group, members := findDirectoryGroup(t, stack); group == nil || group.Name != "sales-team" || !slices.Equal(members, []string{bob.ID}) {
		t.Fatalf("group = %+v members = %v, want sales renamed to sales-team with bob only", group, members)
	}
	originalGroup, _ := findDirectoryGroup(t, stack)
	directory.Do(t, func(conn *ldap.Conn) error {
		modify := ldap.NewModifyRequest("cn=sales-team,"+testing_openldap.PeopleDN, nil)
		modify.Replace("description", []string{"Sales Division"})
		return conn.Modify(modify)
	})

	admin := func(method, path, body string, wantStatus int) []byte {
		t.Helper()
		request := httptest.NewRequest(method, testing_stack.Issuer+"/realms/default/api/admin/v1"+path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", testing_stack.Issuer)
		request.Header.Set(support.CSRFHeader, "csrf")
		request.AddCookie(stack.AdminSessionCookie(t, "default"))
		request.AddCookie(&http.Cookie{Name: "__Secure-" + support.CSRFCookie, Value: "csrf"})
		response := httptest.NewRecorder()
		stack.Echo.ServeHTTP(response, request)
		if response.Code != wantStatus {
			t.Fatalf("%s %s: status=%d body=%s", method, path, response.Code, response.Body.String())
		}
		return response.Body.Bytes()
	}
	var application struct {
		Application struct {
			ID string `json:"id"`
		} `json:"application"`
	}
	if err := json.Unmarshal(admin(http.MethodPost, "/applications",
		`{"name":"Portal","type":"weblink","launch_url":"https://example.test"}`, http.StatusCreated), &application); err != nil {
		t.Fatal(err)
	}
	appID := application.Application.ID
	admin(http.MethodPost, "/applications/"+appID+"/assignments",
		fmt.Sprintf(`{"subject_type":"user","subject_id":%q}`, alice.ID), http.StatusCreated)

	mappedConfig := append(slices.Clone(configBytes), []byte("  attributes:\n    preferred_username: mail\n")...)
	fullSync := func(suffix string) {
		t.Helper()
		content := slices.Clone(mappedConfig)
		if suffix != "" {
			content = fmt.Appendf(content, "  transforms:\n    preferred_username:\n      pattern: '([^@]+)@example\\.test$'\n      replacement: %q\n", "${1}"+suffix)
			content = append(content, []byte("    name:\n      pattern: '^'\n      replacement: 'Staff '\n  group_attributes:\n    name: description\n")...)
			content = fmt.Appendf(content, "  group_transforms:\n    name:\n      pattern: '^'\n      replacement: %q\n", strings.TrimPrefix(suffix, "@")+"-")
		}
		write("config.yaml", content)
		main("", "check")
		if err := os.Remove(filepath.Join(dir, "state", "cursor.json")); err != nil {
			t.Fatal(err)
		}
		if log := main("", "run", "-once"); !strings.Contains(log, `"mode":"full"`) {
			t.Fatalf("full sync log = %s", log)
		}
		wantGroupName := "sales-team"
		bobUsername, wantBobName := "robert@example.test", "Bob"
		if suffix != "" {
			wantGroupName = strings.TrimPrefix(suffix, "@") + "-Sales Division"
			bobUsername, wantBobName = "robert"+suffix, "Staff Bob"
		}
		if group, members := findDirectoryGroup(t, stack); group.ID != originalGroup.ID || group.Name != wantGroupName || !slices.Equal(members, []string{bob.ID}) {
			t.Fatalf("group = %+v members=%v, want name %q, same ID and membership", group, members, wantGroupName)
		}
		bobUser, err := stack.Users.FindByUsername(t.Context(), tenancydomain.DefaultTenantID, bobUsername)
		if err != nil || bobUser == nil || bobUser.ID != bob.ID || bobUser.Name == nil || *bobUser.Name != wantBobName {
			t.Fatalf("bob = %+v, err=%v, want name %q and original ID", bobUser, err, wantBobName)
		}
	}
	assertAlice := func(username string) {
		t.Helper()
		got := findDirectoryUser(t, stack, username)
		if got == nil || got.ID != alice.ID || got.Email != alice.Email {
			t.Fatalf("%s = %+v, want the original Alice %s", username, got, alice.ID)
		}
		assignments, err := stack.ApplicationAssignments.ListByApplication(t.Context(), tenancydomain.DefaultTenantID, appID)
		if err != nil || len(assignments) != 1 || assignments[0].SubjectID != alice.ID {
			t.Fatalf("assignments = %+v, err=%v", assignments, err)
		}
	}

	fullSync("@mapped.test")
	assertAlice("alice@mapped.test")
	fullSync("@next.test")
	assertAlice("alice@next.test")
	if old := findDirectoryUser(t, stack, "alice@mapped.test"); old != nil {
		t.Fatalf("old username = %+v", old)
	}

	admin(http.MethodPost, "/users",
		`{"preferred_username":"alice@blocked.test","name":"Local Alice","email":"local@example.test","password":"river-stone-lantern-42"}`, http.StatusCreated)
	before, err := stack.Users.FindByUsername(t.Context(), tenancydomain.DefaultTenantID, "alice@blocked.test")
	if err != nil || before == nil {
		t.Fatalf("collision target = %+v, err=%v", before, err)
	}
	fullSync("@blocked.test")
	assertAlice("alice@next.test")
	after, err := stack.Users.FindByUsername(t.Context(), tenancydomain.DefaultTenantID, "alice@blocked.test")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("collision target changed: before=%+v after=%+v err=%v", before, after, err)
	}
	if other := findDirectoryUser(t, stack, "robert@blocked.test"); other == nil || other.ID != bob.ID {
		t.Fatalf("other user = %+v, want %s", other, bob.ID)
	}
	var enrollment struct {
		ConnectorID string `json:"connector_id"`
	}
	data, err := os.ReadFile(filepath.Join(dir, "state", "enrollment.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &enrollment); err != nil {
		t.Fatal(err)
	}
	runsPath := "/directory-connectors/" + enrollment.ConnectorID + "/ingestion-runs"
	var runs struct {
		Runs []struct {
			ID string `json:"id"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(admin(http.MethodGet, runsPath, "", http.StatusOK), &runs); err != nil || len(runs.Runs) == 0 {
		t.Fatalf("runs = %+v, err=%v", runs, err)
	}
	var details struct {
		Failures []struct {
			Error string `json:"error"`
		} `json:"failures"`
	}
	if err := json.Unmarshal(admin(http.MethodGet, runsPath+"/"+runs.Runs[0].ID, "", http.StatusOK), &details); err != nil ||
		len(details.Failures) != 1 || details.Failures[0].Error != "username_conflict" {
		t.Fatalf("failures = %+v, err=%v", details.Failures, err)
	}
	fullSync("")
	assertAlice("alice@example.test")
}

// findDirectoryGroup は default のテナントのただ一つの Group と、メンバーの User の ID を返す。
func findDirectoryGroup(t *testing.T, stack *testing_stack.Stack) (*groupdomain.Group, []string) {
	t.Helper()
	groups, err := stack.Groups.ListAll(t.Context(), tenancydomain.DefaultTenantID)
	if err != nil || len(groups) != 1 {
		t.Fatalf("groups = %+v, err = %v", groups, err)
	}
	members, err := stack.Groups.ListMembersByGroup(t.Context(), tenancydomain.DefaultTenantID, groups[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(members))
	for i, member := range members {
		ids[i] = member.UserID
	}
	return groups[0], ids
}

type directoryUser struct{ ID, Email string }

func findDirectoryUser(t *testing.T, stack *testing_stack.Stack, username string) *directoryUser {
	t.Helper()
	found, err := stack.Users.FindByUsername(t.Context(), tenancydomain.DefaultTenantID, username)
	if err != nil || found == nil {
		return nil
	}
	result := &directoryUser{ID: found.ID}
	if found.Email != nil {
		result.Email = *found.Email
	}
	return result
}

// createOpenLDAPConnector は管理者の対話のセッションで Connector を作り、登録トークンを返す。
func createOpenLDAPConnector(t *testing.T, stack *testing_stack.Stack) string {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, testing_stack.Issuer+"/realms/default/api/admin/v1/directory-connectors",
		strings.NewReader(`{"display_name":"OpenLDAP"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", testing_stack.Issuer)
	request.Header.Set(support.CSRFHeader, "csrf")
	request.AddCookie(stack.AdminSessionCookie(t, "default"))
	request.AddCookie(&http.Cookie{Name: "__Secure-" + support.CSRFCookie, Value: "csrf"})
	recorder := httptest.NewRecorder()
	stack.Echo.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create connector status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var grant struct {
		EnrollmentToken string `json:"enrollment_token"`
	}
	if err := json.NewDecoder(io.Reader(recorder.Body)).Decode(&grant); err != nil {
		t.Fatal(err)
	}
	return grant.EnrollmentToken
}
