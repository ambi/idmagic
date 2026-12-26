//go:build sambaad

package ldap_goldap_test

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"

	directoryconnectordomain "github.com/ambi/idmagic/idmagic/directoryconnector/internal/domain"
	"github.com/ambi/idmagic/idmagic/directoryconnector/internal/ldap_goldap"
	"github.com/ambi/idmagic/idmagic/directoryconnector/testing_sambaad"
)

func sambaDirectory(t *testing.T, server *testing_sambaad.Server) *ldap_goldap.Directory {
	t.Helper()
	directory, err := ldap_goldap.New(ldap_goldap.Config{
		URL: server.LDAPSURL, TLS: server.TLS(t), Dialect: directoryconnectordomain.ActiveDirectory,
		BindDN: testing_sambaad.AdminDN, BindPassword: testing_sambaad.AdminPassword, PageSize: 2, Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

// readUsers は、Active Directory の読み取り方で一回の取り込みの計画を立て、その検索の結果を写した項目を返す。
func readUsers(t *testing.T, directory *ldap_goldap.Directory, prev *directoryconnectordomain.Cursor) (directoryconnectordomain.Plan, map[string]directoryconnectordomain.Item) {
	t.Helper()
	session, err := directory.Connect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	root, err := session.RootInfo(t.Context())
	if err != nil {
		t.Fatalf("RootInfo: %v", err)
	}
	scope := directoryconnectordomain.Scope{BaseDNs: []string{testing_sambaad.UsersDN}, Filter: directoryconnectordomain.DefaultUserFilter(directoryconnectordomain.ActiveDirectory)}
	plan := directoryconnectordomain.PlanRun(directoryconnectordomain.ActiveDirectory, scope, prev, root, time.Now(), 24*time.Hour)
	mapping, err := directoryconnectordomain.EffectiveMapping(directoryconnectordomain.ActiveDirectory, nil)
	if err != nil {
		t.Fatal(err)
	}
	items := map[string]directoryconnectordomain.Item{}
	err = session.Search(t.Context(), testing_sambaad.UsersDN, plan.Filter,
		directoryconnectordomain.RequestedAttributes(directoryconnectordomain.ActiveDirectory, mapping),
		func(page []directoryconnectordomain.Entry) error {
			for _, entry := range page {
				item, err := directoryconnectordomain.MapEntry(directoryconnectordomain.ActiveDirectory, directoryconnectordomain.AttributeMapping{Attributes: mapping}, entry)
				if err != nil {
					t.Logf("skipped %s: %v", entry.DN, err)
					continue
				}
				items[item.PreferredUsername] = item
			}
			return nil
		})
	if err != nil {
		t.Fatalf("Search(%s): %v", plan.Filter, err)
	}
	return plan, items
}

// 隔離した Samba AD の DC から、Active Directory の読み取り方で利用者を取り込む。
// 期待値は MS-ADTS の属性の意味から書く。objectGUID は 16 バイトの不変 ID、userAccountControl の 0x2 は
// ACCOUNTDISABLE、変更は uSNChanged を rootDSE の highestCommittedUSN の範囲で進め、
// userPrincipalName は start.sh の samba-tool が作った alice@example.com である。
//
//spec:covers REQ-DIRECTORYCONNECTOR-004, REQ-DIRECTORYCONNECTOR-005, REQ-DIRECTORYCONNECTOR-006: 実物の AD の DC から objectGUID を不変 ID に、userPrincipalName を利用者名に、userAccountControl を有効の可否に写し、uSNChanged の差分の同期で無効化を同じ利用者へ反映すること
func TestActiveDirectoryDialectReadsSambaAD(t *testing.T) {
	t.Parallel()
	server := testing_sambaad.Start(t)
	directory := sambaDirectory(t, server)

	full, users := readUsers(t, directory, nil)
	if full.Mode != directoryconnectordomain.ModeFull || full.Next.USN <= 0 || full.Next.Server == "" {
		t.Fatalf("first plan = %+v, want a full run that remembers the DC and its highestCommittedUSN", full)
	}
	alice, ok := users["alice@example.com"]
	if !ok {
		t.Fatalf("users = %v, want alice@example.com", keys(users))
	}
	if guid, err := base64.StdEncoding.DecodeString(alice.ExternalID); err != nil || len(guid) != 16 {
		t.Fatalf("alice's immutable id %q is not a 16-byte objectGUID", alice.ExternalID)
	}
	if !alice.Enabled || alice.OnPremisesImmutableID != alice.ExternalID {
		t.Fatalf("alice = %+v, want enabled with the objectGUID as the on-premises immutable id", alice)
	}

	server.SambaTool(t, "user", "disable", testing_sambaad.Alice)
	incremental, changed := readUsers(t, directory, &full.Next)
	if incremental.Mode != directoryconnectordomain.ModeIncremental || incremental.Next.USN <= full.Next.USN {
		t.Fatalf("second plan = %+v, want an incremental run past USN %d", incremental, full.Next.USN)
	}
	disabled, ok := changed["alice@example.com"]
	if !ok || disabled.Enabled || disabled.ExternalID != alice.ExternalID {
		t.Fatalf("incremental users = %+v, want alice disabled with the same immutable id", changed)
	}
	for name := range changed {
		if name != "alice@example.com" {
			t.Errorf("the incremental run returned %s, which did not change", name)
		}
	}
}

// 隔離した Samba AD の DC で、委任認証の bind の結果を確かめる。
// 期待値は Microsoft の LDAP の bind の誤りの診断（data 52e は資格情報の誤り、533 は無効、773 は次回のログオンで
// パスワードの変更が要る）から書く。
//
//spec:covers REQ-DIRECTORYCONNECTOR-008: 実物の AD の DC で、objectGUID で利用者を解決して bind し、誤ったパスワード、無効な利用者、変更が要るパスワードを区別すること
func TestDelegatedPasswordAgainstSambaAD(t *testing.T) {
	t.Parallel()
	server := testing_sambaad.Start(t)
	directory := sambaDirectory(t, server)
	_, users := readUsers(t, directory, nil)
	alice, ok := users["alice@example.com"]
	if !ok {
		t.Fatalf("users = %v, want alice@example.com", keys(users))
	}
	scope := directoryconnectordomain.Scope{BaseDNs: []string{testing_sambaad.UsersDN}, Filter: directoryconnectordomain.DefaultUserFilter(directoryconnectordomain.ActiveDirectory)}

	if got := directory.VerifyPassword(t.Context(), scope, alice.ExternalID, testing_sambaad.AlicePassword); got != "accepted" {
		t.Fatalf("alice's password: %s, want accepted", got)
	}
	//spec:covers REQ-SOURCING-034: AD の sourceAnchor が objectGUID と異なる場合も同じエントリの不変 ID を照合する。
	if got := directory.VerifySourceAnchor(t.Context(), scope, alice.ExternalID, alice.ExternalID, "objectGUID"); got != "accepted" {
		t.Fatalf("objectGUID verification: %s", got)
	}
	anchor := []byte("0123456789abcdef")
	anchorValue := base64.StdEncoding.EncodeToString(anchor)
	server.Do(t, func(conn *ldap.Conn) error {
		change := ldap.NewModifyRequest("CN=alice,"+testing_sambaad.UsersDN, nil)
		change.Replace("mS-DS-ConsistencyGuid", []string{string(anchor)})
		return conn.Modify(change)
	})
	if got := directory.VerifySourceAnchor(t.Context(), scope, alice.ExternalID, anchorValue, "mS-DS-ConsistencyGuid"); got != "accepted" {
		t.Fatalf("ConsistencyGuid verification: %s", got)
	}
	if got := directory.VerifySourceAnchor(t.Context(), scope, alice.ExternalID, alice.ExternalID, "mS-DS-ConsistencyGuid"); got != "invalid_credentials" {
		t.Fatalf("mismatched sourceAnchor: %s", got)
	}
	server.Do(t, func(conn *ldap.Conn) error {
		change := ldap.NewModifyRequest("CN=svc-sso,"+testing_sambaad.UsersDN, nil)
		change.Replace("mS-DS-ConsistencyGuid", []string{string(anchor)})
		return conn.Modify(change)
	})
	if got := directory.VerifySourceAnchor(t.Context(), scope, alice.ExternalID, anchorValue, "mS-DS-ConsistencyGuid"); got == "accepted" {
		t.Fatal("duplicated sourceAnchor accepted")
	}
	if got := directory.VerifyPassword(t.Context(), scope, alice.ExternalID, "wrong-password"); got != "invalid_credentials" {
		t.Fatalf("a wrong password: %s, want invalid_credentials", got)
	}
	if got := directory.VerifyIdentifierPassword(t.Context(), scope, alice.ExternalID, testing_sambaad.AlicePassword, "userPrincipalName", "ALICE@EXAMPLE.COM"); got != "accepted" {
		t.Fatalf("alice's UPN: %s, want accepted", got)
	}
	if got := directory.VerifyIdentifierPassword(t.Context(), scope, alice.ExternalID, testing_sambaad.AlicePassword, "userPrincipalName", "bob@example.com"); got != "invalid_credentials" {
		t.Fatalf("another UPN: %s, want invalid_credentials", got)
	}

	server.Do(t, func(conn *ldap.Conn) error {
		change := ldap.NewModifyRequest("CN=alice,"+testing_sambaad.UsersDN, nil)
		change.Replace("pwdLastSet", []string{"0"})
		return conn.Modify(change)
	})
	if got := directory.VerifyPassword(t.Context(), scope, alice.ExternalID, testing_sambaad.AlicePassword); got != "password_change_required" {
		t.Errorf("a password that must change: %s, want password_change_required", got)
	}

	server.SambaTool(t, "user", "disable", testing_sambaad.Alice)
	if got := directory.VerifyPassword(t.Context(), scope, alice.ExternalID, testing_sambaad.AlicePassword); got != "account_disabled" {
		t.Errorf("a disabled user: %s, want account_disabled", got)
	}
}

func keys(items map[string]directoryconnectordomain.Item) []string {
	names := make([]string, 0, len(items))
	for name := range items {
		names = append(names, name)
	}
	return names
}

// 隔離した Samba AD の DC で、選んだグループの直接のメンバーを読む。
// Windows の DC は値の多い属性を MaxValRange（既定 1,500）ごとに `member;range=<始め>-<終わり>` で返すので、
// 1,500 を超える値を持つグループで、検索がすべての値を範囲の付かない `member` として返し、続きの範囲の要求で
// 残りの値を読めることを確かめる。
//
//spec:covers REQ-DIRECTORYCONNECTOR-009: 実物の AD の DC で、objectGUID と cn でグループを写し、1,500 を超える member の値をすべて返し、member;range の続きの要求で残りの値を読むこと
func TestActiveDirectoryGroupReadsEveryMember(t *testing.T) {
	t.Parallel()
	server := testing_sambaad.Start(t)
	const memberCount = 1600
	want := map[string]bool{}
	server.Do(t, func(conn *ldap.Conn) error {
		members := make([]string, 0, memberCount)
		for i := range memberCount {
			dn := fmt.Sprintf("CN=Contact %04d,%s", i, testing_sambaad.UsersDN)
			add := ldap.NewAddRequest(dn, nil)
			add.Attribute("objectClass", []string{"contact"})
			if err := conn.Add(add); err != nil {
				return fmt.Errorf("add %s: %w", dn, err)
			}
			members = append(members, dn)
			want[directoryconnectordomain.NormalizeDN(dn)] = true
		}
		group := ldap.NewAddRequest("CN=Everyone Large,"+testing_sambaad.UsersDN, nil)
		group.Attribute("objectClass", []string{"group"})
		group.Attribute("sAMAccountName", []string{"everyone-large"})
		group.Attribute("member", members)
		return conn.Add(group)
	})

	session, err := sambaDirectory(t, server).Connect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	var groups []directoryconnectordomain.Entry
	err = session.Search(t.Context(), testing_sambaad.UsersDN, "(&(objectClass=group)(cn=Everyone Large))",
		directoryconnectordomain.GroupAttributes(directoryconnectordomain.ActiveDirectory, directoryconnectordomain.AttributeMapping{}),
		func(page []directoryconnectordomain.Entry) error {
			groups = append(groups, page...)
			return nil
		})
	if err != nil || len(groups) != 1 {
		t.Fatalf("groups = %d, err = %v", len(groups), err)
	}
	ids := map[string]string{}
	for dn := range want {
		ids[dn] = dn
	}
	item, err := directoryconnectordomain.MapGroupEntry(directoryconnectordomain.ActiveDirectory, directoryconnectordomain.AttributeMapping{}, groups[0], ids)
	if err != nil {
		t.Fatal(err)
	}
	if guid, err := base64.StdEncoding.DecodeString(item.ExternalID); err != nil || len(guid) != 16 || item.Name != "Everyone Large" {
		t.Fatalf("group = %s %q, want a 16-byte objectGUID and the cn", item.ExternalID, item.Name)
	}
	for _, attribute := range groups[0].Attributes {
		if strings.Contains(attribute.Name, ";range=") {
			t.Fatalf("the search returned the ranged attribute %s", attribute.Name)
		}
	}
	if len(item.Members) != memberCount {
		t.Fatalf("members = %d, want %d", len(item.Members), memberCount)
	}

	// Samba は MaxValRange で値を区切らずに返すので、Windows の DC が最初に返す形を与え、続きの範囲の
	// 要求に実物の DC が応じて、残りの値をすべて返すことを確かめる。
	var first [][]byte
	for _, attribute := range groups[0].Attributes {
		if strings.EqualFold(attribute.Name, "member") {
			first = attribute.Values[:1500]
		}
	}
	name, all, err := ldap_goldap.CompleteRangeOn(t.Context(), session, groups[0].DN, "member;range=0-1499", first)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, value := range all {
		got[directoryconnectordomain.NormalizeDN(string(value))] = true
	}
	if name != "member" || len(all) != memberCount || len(got) != memberCount {
		t.Fatalf("completed %s with %d values (%d distinct), want member with %d", name, len(all), len(got), memberCount)
	}
	for dn := range want {
		if !got[dn] {
			t.Fatalf("the completed range lacks %s", dn)
		}
	}
}
