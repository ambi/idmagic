package domain

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Entry は検索が返した一件である。LDAP の属性名は大文字と小文字を区別しない。
type Entry struct {
	DN         string
	Attributes []Attribute
}

type Attribute struct {
	Name   string
	Values [][]byte
}

func (e Entry) first(name string) ([]byte, bool) {
	for _, attribute := range e.Attributes {
		if strings.EqualFold(attribute.Name, name) && len(attribute.Values) > 0 {
			return attribute.Values[0], true
		}
	}
	return nil, false
}

// single は LDAP 属性の値が一つだけの場合に返す。
func (e Entry) single(name string) string {
	var values [][]byte
	for _, attribute := range e.Attributes {
		if strings.EqualFold(attribute.Name, name) {
			values = append(values, attribute.Values...)
		}
	}
	if len(values) != 1 {
		return ""
	}
	return string(values[0])
}

// Mapping は User の項目の属性名から LDAP の属性名への対応である。
type Mapping map[string]string

// SupportsTransform は取り込み可能な標準の文字列属性に変換を許す。
func (m Mapping) SupportsTransform(name string) bool {
	_, mapped := m[name]
	return mapped && name != attrOnPremisesImmutableID && !strings.HasPrefix(name, customAttributePrefix)
}

const customAttributePrefix = "custom:"

var customAttributeKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// 写せる属性の名前。preferred_username は必須である。
const (
	attrPreferredUsername = "preferred_username"
	attrName              = "name"
	attrGivenName         = "given_name"
	attrFamilyName        = "family_name"
	attrEmail             = "email"
	attrEmployeeNumber    = "employee_number"
	attrDepartment        = "department"
	// attrOnPremisesImmutableID は Entra の sourceAnchor である。AD だけが写し、値のバイト列を
	// Entra Connect と同じ標準の base64 にする。
	attrOnPremisesImmutableID = "on_premises_immutable_id"
)

func defaultMapping(dialect Dialect) Mapping {
	if dialect == ActiveDirectory {
		return Mapping{
			attrPreferredUsername: "userPrincipalName", attrName: "displayName", attrGivenName: "givenName",
			attrFamilyName: "sn", attrEmail: "mail", attrEmployeeNumber: "employeeNumber", attrDepartment: "department",
			attrOnPremisesImmutableID: adObjectGUID,
		}
	}
	return Mapping{
		attrPreferredUsername: "uid", attrName: "cn", attrGivenName: "givenName",
		attrFamilyName: "sn", attrEmail: "mail", attrEmployeeNumber: "employeeNumber", attrDepartment: "departmentNumber",
	}
}

// EffectiveMapping は方言のデフォルト値に設定の上書きを重ねる。写せない属性名の上書きは拒否する。
func EffectiveMapping(dialect Dialect, overrides map[string]string) (Mapping, error) {
	mapping := defaultMapping(dialect)
	for name, ldapName := range overrides {
		key, custom := strings.CutPrefix(name, customAttributePrefix)
		if _, known := mapping[name]; !known && (!custom || !customAttributeKey.MatchString(key)) {
			return nil, fmt.Errorf("ldap.attributes: unknown attribute %q", name)
		}
		if strings.TrimSpace(ldapName) == "" {
			return nil, fmt.Errorf("ldap.attributes: empty ldap attribute for %q", name)
		}
		mapping[name] = ldapName
	}
	return mapping, nil
}

const (
	adObjectGUID         = "objectGUID"
	adObjectSID          = "objectSid"
	adAccountControl     = "userAccountControl"
	adAccountDisabledBit = 0x2
	openLDAPEntryUUID    = "entryUUID"
)

// RequestedAttributes は検索で要求する属性である。対応付けに使うものだけを読む。
func RequestedAttributes(dialect Dialect, mapping Mapping) []string {
	requested := []string{openLDAPEntryUUID}
	if dialect == ActiveDirectory {
		requested = []string{adObjectGUID, adAccountControl, adObjectSID}
	}
	for _, name := range slices.Compact(slices.Sorted(maps.Values(mapping))) {
		if !slices.ContainsFunc(requested, func(r string) bool { return strings.EqualFold(r, name) }) {
			requested = append(requested, name)
		}
	}
	return requested
}

// IncompleteEntryError は、不変 ID かユーザー名に必要な属性がないエントリである。Connector は
// そのエントリを送らずに同期を続ける。
type IncompleteEntryError struct {
	DN        string
	Attribute string
}

func (e *IncompleteEntryError) Error() string {
	return fmt.Sprintf("ldap entry %q has no usable %s", e.DN, e.Attribute)
}

// MapEntry はエントリを User の項目へ写す (REQ-DIRECTORYCONNECTOR-004)。
func MapEntry(dialect Dialect, mapping AttributeMapping, entry Entry) (Item, error) {
	item := Item{Enabled: true}
	missing := func(attribute string) (Item, error) {
		return Item{}, &IncompleteEntryError{DN: entry.DN, Attribute: attribute}
	}
	switch dialect {
	case ActiveDirectory:
		guid, ok := entry.first(adObjectGUID)
		if !ok || len(guid) != 16 {
			return missing(adObjectGUID)
		}
		item.ExternalID = base64.StdEncoding.EncodeToString(guid)
		item.ADObjectSID = domainAccountSID([]byte(entry.single(adObjectSID)))
		control, ok := entry.first(adAccountControl)
		flags, err := strconv.ParseInt(string(control), 10, 64)
		if !ok || err != nil {
			return missing(adAccountControl)
		}
		item.Enabled = flags&adAccountDisabledBit == 0
	default:
		uuid, ok := entry.first(openLDAPEntryUUID)
		if !ok || len(uuid) == 0 {
			return missing(openLDAPEntryUUID)
		}
		item.ExternalID = string(uuid)
	}
	value := func(name string) string {
		raw, _ := entry.first(mapping.Attributes[name])
		return string(raw)
	}
	if item.PreferredUsername = value(attrPreferredUsername); item.PreferredUsername == "" {
		return missing(mapping.Attributes[attrPreferredUsername])
	}
	item.PreferredUsername = mapping.transform(attrPreferredUsername, item.PreferredUsername)
	if mapping.Transforms[attrPreferredUsername] != nil && strings.TrimSpace(item.PreferredUsername) == "" {
		return Item{}, fmt.Errorf("ldap entry %q: preferred_username transform produced an empty username", entry.DN)
	}
	item.Name = mapping.transform(attrName, value(attrName))
	item.GivenName = mapping.transform(attrGivenName, value(attrGivenName))
	item.FamilyName = mapping.transform(attrFamilyName, value(attrFamilyName))
	item.Email = mapping.transform(attrEmail, value(attrEmail))
	item.EmployeeNumber = mapping.transform(attrEmployeeNumber, value(attrEmployeeNumber))
	item.Department = mapping.transform(attrDepartment, value(attrDepartment))
	for name, ldapName := range mapping.Attributes {
		key, custom := strings.CutPrefix(name, customAttributePrefix)
		if !custom {
			continue
		}
		if item.CustomAttributes == nil {
			item.CustomAttributes = make(map[string]string)
		}
		item.CustomAttributes[key] = entry.single(ldapName)
	}
	if dialect == ActiveDirectory {
		if raw, ok := entry.first(mapping.Attributes[attrOnPremisesImmutableID]); ok {
			item.OnPremisesImmutableID = base64.StdEncoding.EncodeToString(raw)
		}
	}
	return item, nil
}

// domainAccountSID は AD のドメイン SID と RID を持つ objectSid を文字列にする。
func domainAccountSID(raw []byte) string {
	if len(raw) != 28 || raw[0] != 1 || raw[1] != 5 || binary.BigEndian.Uint64(raw[:8])&0xffffffffffff != 5 || binary.LittleEndian.Uint32(raw[8:12]) != 21 {
		return ""
	}
	return fmt.Sprintf("S-1-5-21-%d-%d-%d-%d", binary.LittleEndian.Uint32(raw[12:16]), binary.LittleEndian.Uint32(raw[16:20]), binary.LittleEndian.Uint32(raw[20:24]), binary.LittleEndian.Uint32(raw[24:28]))
}
