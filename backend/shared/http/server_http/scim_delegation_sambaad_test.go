//go:build sambaad

package server_http_test

import (
	"encoding/base64"
	"testing"

	"github.com/ambi/idmagic/backend/directoryconnector/testing_connector"
	"github.com/ambi/idmagic/backend/directoryconnector/testing_sambaad"
	"github.com/go-ldap/ldap/v3"
)

//spec:covers REQ-SOURCING-034 REQ-DIRECTORYCONNECTOR-011: 実物の Samba AD に SCIM User を関連付け、別名と AD のパスワードでログインし、解除後の拒否を確認する。
func TestSCIMUserDelegationAgainstSambaAD(t *testing.T) {
	server := testing_sambaad.Start(t)
	anchor := []byte("0123456789abcdef")
	var guid string
	server.Do(t, func(conn *ldap.Conn) error {
		result, err := conn.Search(ldap.NewSearchRequest(testing_sambaad.UsersDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 0, false, "(sAMAccountName=alice)", []string{"objectGUID"}, nil))
		if err != nil {
			return err
		}
		if len(result.Entries) != 1 {
			t.Fatalf("alice search: %v", result.Entries)
		}
		guid = base64.StdEncoding.EncodeToString(result.Entries[0].GetEqualFoldRawAttributeValue("objectGUID"))
		change := ldap.NewModifyRequest(result.Entries[0].DN, nil)
		change.Replace("mS-DS-ConsistencyGuid", []string{string(anchor)})
		return conn.Modify(change)
	})
	directory := testing_connector.ActiveDirectory(t, server.LDAPSURL, server.TLS(t), testing_sambaad.AdminDN, testing_sambaad.AdminPassword, testing_sambaad.UsersDN)
	testSCIMUserDelegation(t, directory, guid, base64.StdEncoding.EncodeToString(anchor), testing_sambaad.AlicePassword, "alice@example.com")
}
