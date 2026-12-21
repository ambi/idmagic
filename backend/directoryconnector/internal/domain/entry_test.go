package domain

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func entry(dn string, attributes ...any) Entry {
	e := Entry{DN: dn}
	for i := 0; i < len(attributes); i += 2 {
		attribute := Attribute{Name: attributes[i].(string)}
		switch values := attributes[i+1].(type) {
		case string:
			attribute.Values = [][]byte{[]byte(values)}
		case []byte:
			attribute.Values = [][]byte{values}
		case []string:
			for _, v := range values {
				attribute.Values = append(attribute.Values, []byte(v))
			}
		}
		e.Attributes = append(e.Attributes, attribute)
	}
	return e
}

// objectGUID {6f9619ff-8b86-d011-b42d-00c04fc964ff} の通信上の 16 バイト。
var guid = []byte{0xff, 0x19, 0x96, 0x6f, 0x86, 0x8b, 0x11, 0xd0, 0xb4, 0x2d, 0x00, 0xc0, 0x4f, 0xc9, 0x64, 0xff}

//spec:covers REQ-DIRECTORYCONNECTOR-004: AD のデフォルトの対応で、objectGUID の base64 を不変 ID にし、ACCOUNTDISABLE を無効として写し、多値の最初の値を使い、値のない属性を空にする。
func TestMapEntryFromActiveDirectory(t *testing.T) {
	mapping, err := EffectiveMapping(ActiveDirectory, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := MapEntry(ActiveDirectory, AttributeMapping{Attributes: mapping}, entry("CN=Alice,OU=Staff",
		"objectGUID", guid, "sAMAccountName", "alice", "userPrincipalName", "alice@contoso.com", "displayName", "Alice Liddell",
		"givenName", "Alice", "SN", "Liddell", "mail", []string{"alice@corp.example", "a@corp.example"},
		"employeeNumber", "E-1", "userAccountControl", "514"))
	if err != nil {
		t.Fatal(err)
	}
	want := Item{
		ExternalID: "/xmWb4aLEdC0LQDAT8lk/w==", Enabled: false, PreferredUsername: "alice@contoso.com",
		Name: "Alice Liddell", GivenName: "Alice", FamilyName: "Liddell", Email: "alice@corp.example", EmployeeNumber: "E-1",
		OnPremisesImmutableID: "/xmWb4aLEdC0LQDAT8lk/w==",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("item = %+v, want %+v", got, want)
	}

	enabled, err := MapEntry(ActiveDirectory, AttributeMapping{Attributes: mapping}, entry("CN=Bob", "objectGUID", guid, "userPrincipalName", "bob", "userAccountControl", "512"))
	if err != nil || !enabled.Enabled {
		t.Fatalf("userAccountControl 512: item=%+v err=%v, want enabled", enabled, err)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-004: OpenLDAP のデフォルトの対応と上書きした対応で、entryUUID を不変 ID にして常に有効として写す。
func TestMapEntryFromOpenLDAP(t *testing.T) {
	mapping, err := EffectiveMapping(OpenLDAP, map[string]string{"email": "mailAlternateAddress"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := MapEntry(OpenLDAP, AttributeMapping{Attributes: mapping}, entry("uid=carol,ou=people",
		"entryUUID", "a51b5086-63a5-1041-89ef-19b4010f7284", "uid", "carol", "cn", "Carol",
		"mail", "ignored@example.test", "mailAlternateAddress", "carol@example.test", "departmentNumber", "R&D"))
	if err != nil {
		t.Fatal(err)
	}
	want := Item{
		ExternalID: "a51b5086-63a5-1041-89ef-19b4010f7284", Enabled: true, PreferredUsername: "carol",
		Name: "Carol", Email: "carol@example.test", Department: "R&D",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("item = %+v, want %+v", got, want)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-004: 不変 ID かユーザー名の属性のないエントリを、欠けた属性の名前とともに拒否する。
func TestMapEntryRefusesAnEntryWithoutIdentity(t *testing.T) {
	mapping, _ := EffectiveMapping(ActiveDirectory, nil)
	cases := map[string]struct {
		entry   Entry
		missing string
	}{
		"no objectGUID":        {entry("CN=X", "userPrincipalName", "x", "userAccountControl", "512"), "objectGUID"},
		"short objectGUID":     {entry("CN=X", "objectGUID", guid[:15], "userPrincipalName", "x", "userAccountControl", "512"), "objectGUID"},
		"no userPrincipalName": {entry("CN=X", "objectGUID", guid, "userAccountControl", "512"), "userPrincipalName"},
		"no account control":   {entry("CN=X", "objectGUID", guid, "userPrincipalName", "x"), "userAccountControl"},
	}
	for name, c := range cases {
		_, err := MapEntry(ActiveDirectory, AttributeMapping{Attributes: mapping}, c.entry)
		var incomplete *IncompleteEntryError
		if !errors.As(err, &incomplete) || incomplete.Attribute != c.missing || incomplete.DN != "CN=X" {
			t.Errorf("%s: error = %v, want missing %s", name, err, c.missing)
		}
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-004: 値を持たない属性を、属性がないものとして扱う。
func TestMapEntryTreatsAnAttributeWithoutValuesAsMissing(t *testing.T) {
	mapping, _ := EffectiveMapping(OpenLDAP, nil)
	e := entry("uid=x", "entryUUID", "u-1", "uid", "x")
	e.Attributes = append(e.Attributes, Attribute{Name: "mail"})
	got, err := MapEntry(OpenLDAP, AttributeMapping{Attributes: mapping}, e)
	if err != nil || got.Email != "" {
		t.Fatalf("item=%+v err=%v, want an empty email", got, err)
	}
	e.Attributes[0].Values = nil
	var incomplete *IncompleteEntryError
	if _, err := MapEntry(OpenLDAP, AttributeMapping{Attributes: mapping}, e); !errors.As(err, &incomplete) || incomplete.Attribute != "entryUUID" {
		t.Fatalf("error = %v, want a missing entryUUID", err)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-003, REQ-DIRECTORYCONNECTOR-004: 方言のデフォルトのフィルターは仕様の値であり、検索は不変 ID、AD の無効の判定、対応付けの属性だけを要求する。
func TestDefaultsAndRequestedAttributesFollowTheDialect(t *testing.T) {
	if got := DefaultUserFilter(ActiveDirectory); got != "(&(objectCategory=person)(objectClass=user))" {
		t.Fatalf("active directory filter = %s", got)
	}
	if got := DefaultUserFilter(OpenLDAP); got != "(objectClass=inetOrgPerson)" {
		t.Fatalf("openldap filter = %s", got)
	}
	ad, _ := EffectiveMapping(ActiveDirectory, nil)
	want := []string{"objectGUID", "userAccountControl", "objectSid", "department", "displayName", "employeeNumber", "givenName", "mail", "sn", "userPrincipalName"}
	if got := RequestedAttributes(ActiveDirectory, ad); !slices.Equal(got, want) {
		t.Fatalf("active directory attributes = %v, want %v", got, want)
	}
	ldap, _ := EffectiveMapping(OpenLDAP, nil)
	want = []string{"entryUUID", "cn", "departmentNumber", "employeeNumber", "givenName", "mail", "sn", "uid"}
	if got := RequestedAttributes(OpenLDAP, ldap); !slices.Equal(got, want) {
		t.Fatalf("openldap attributes = %v, want %v", got, want)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-004: AD の objectSid を User の認証用 SID として写し、多値や不正なバイト列を省略する。
func TestMapEntryCarriesADObjectSID(t *testing.T) {
	mapping, _ := EffectiveMapping(ActiveDirectory, nil)
	raw := []byte{1, 5, 0, 0, 0, 0, 0, 5, 21, 0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0, 232, 3, 0, 0}
	e := entry("CN=Alice", "objectGUID", guid, "userPrincipalName", "alice@example.com", "userAccountControl", "512", "objectSid", raw)
	got, err := MapEntry(ActiveDirectory, AttributeMapping{Attributes: mapping}, e)
	if err != nil || got.ADObjectSID != "S-1-5-21-1-2-3-1000" {
		t.Fatalf("SID = %q, err = %v", got.ADObjectSID, err)
	}
	for _, values := range [][][]byte{{raw, raw}, {raw[:27]}} {
		e.Attributes[len(e.Attributes)-1].Values = values
		got, err := MapEntry(ActiveDirectory, AttributeMapping{Attributes: mapping}, e)
		if err != nil || got.ADObjectSID != "" {
			t.Fatalf("invalid SID = %q, err = %v", got.ADObjectSID, err)
		}
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-004: AD の on_premises_immutable_id を、デフォルトでは objectGUID の、上書きでは mS-DS-ConsistencyGuid のバイト列の標準の base64 にし、値のない属性を空にし、OpenLDAP の上書きを拒否する。
func TestMapEntryCarriesTheEntraSourceAnchor(t *testing.T) {
	// mS-DS-ConsistencyGuid は objectGUID と別の 16 バイトである。標準の base64 で + と / が現れる値にする。
	consistency := []byte{0xfb, 0xff, 0xbf, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d}
	account := func(attributes ...any) Entry {
		return entry("CN=Alice", append([]any{"objectGUID", guid, "userPrincipalName", "alice@contoso.com", "userAccountControl", "512"}, attributes...)...)
	}

	defaults, _ := EffectiveMapping(ActiveDirectory, nil)
	if got, err := MapEntry(ActiveDirectory, AttributeMapping{Attributes: defaults}, account("mS-DS-ConsistencyGuid", consistency)); err != nil || got.OnPremisesImmutableID != "/xmWb4aLEdC0LQDAT8lk/w==" {
		t.Fatalf("default: item=%+v err=%v, want the objectGUID base64", got, err)
	}

	consistencyGuid, err := EffectiveMapping(ActiveDirectory, map[string]string{"on_premises_immutable_id": "mS-DS-ConsistencyGuid"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := MapEntry(ActiveDirectory, AttributeMapping{Attributes: consistencyGuid}, account("ms-ds-consistencyguid", consistency))
	if err != nil || got.OnPremisesImmutableID != "+/+/AQIDBAUGBwgJCgsMDQ==" || got.ExternalID != "/xmWb4aLEdC0LQDAT8lk/w==" {
		t.Fatalf("consistency guid: item=%+v err=%v, want the ConsistencyGuid base64 and the objectGUID external id", got, err)
	}
	if got, err := MapEntry(ActiveDirectory, AttributeMapping{Attributes: consistencyGuid}, account()); err != nil || got.OnPremisesImmutableID != "" {
		t.Fatalf("no consistency guid: item=%+v err=%v, want an empty source anchor", got, err)
	}

	if _, err := EffectiveMapping(OpenLDAP, map[string]string{"on_premises_immutable_id": "entryUUID"}); err == nil {
		t.Fatal("openldap accepted an on_premises_immutable_id mapping")
	}
	openldap, _ := EffectiveMapping(OpenLDAP, nil)
	if got, err := MapEntry(OpenLDAP, AttributeMapping{Attributes: openldap}, entry("uid=x", "entryUUID", "u-1", "uid", "x")); err != nil || got.OnPremisesImmutableID != "" {
		t.Fatalf("openldap: item=%+v err=%v, want no source anchor", got, err)
	}
}

func TestEffectiveMappingRefusesAnUnknownAttribute(t *testing.T) {
	if _, err := EffectiveMapping(OpenLDAP, map[string]string{"phone": "telephoneNumber"}); err == nil {
		t.Fatal("unknown canonical attribute accepted")
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-004: AD の UPN をユーザー名とは別のカスタム属性へ対応付けられること。
func TestEffectiveMappingIncludesADUPNAsCustomAttribute(t *testing.T) {
	mapping, err := EffectiveMapping(ActiveDirectory, map[string]string{
		"preferred_username":                     "sAMAccountName",
		"custom:on_premises_user_principal_name": "userPrincipalName",
	})
	if err != nil {
		t.Fatal(err)
	}
	requested := RequestedAttributes(ActiveDirectory, mapping)
	for _, name := range []string{"sAMAccountName", "userPrincipalName"} {
		if !slices.Contains(requested, name) {
			t.Fatalf("requested attributes missing %s: %v", name, requested)
		}
	}
	for _, test := range []struct {
		name string
		upn  []string
		want string
	}{
		{name: "single", upn: []string{"Yamada@corp.local"}, want: "Yamada@corp.local"},
		{name: "missing"},
		{name: "multiple", upn: []string{"Yamada@corp.local", "other@corp.local"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := MapEntry(ActiveDirectory, AttributeMapping{Attributes: mapping}, entry("CN=Yamada", "objectGUID", guid, "sAMAccountName", "yamada", "userPrincipalName", test.upn, "userAccountControl", "512"))
			if err != nil {
				t.Fatal(err)
			}
			value, present := got.CustomAttributes["on_premises_user_principal_name"]
			if got.PreferredUsername != "yamada" || !present || value != test.want {
				t.Fatalf("item = %+v, want username yamada and UPN %q", got, test.want)
			}
		})
	}
}
