package domain

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// GroupItem は Group の項目である。TypeSpec の IdMagic.Sourcing の DirectoryGroupItem に従う。
// Connector は削除の項目を送らない。
type GroupItem struct {
	ExternalID string   `json:"external_id"`
	Name       string   `json:"name"`
	Members    []string `json:"members"`
}

// Group のバッチの上限 (REQ-DIRECTORYCONNECTOR-009)。MaxBatchBytes は本文の上限 64 KiB から、
// バッチの ID と外側の JSON の分を除いた余裕を持たせた値である。
const (
	MaxBatchMembers = 1000
	MaxBatchBytes   = 60 << 10
)

const (
	groupNameAttribute   = "cn"
	groupMemberAttribute = "member"
)

func EffectiveGroupMapping(overrides map[string]string) (Mapping, error) {
	mapping := Mapping{attrName: groupNameAttribute}
	for name, ldapName := range overrides {
		if name != attrName {
			return nil, fmt.Errorf("ldap.group_attributes: unknown attribute %q", name)
		}
		if strings.TrimSpace(ldapName) == "" {
			return nil, fmt.Errorf("ldap.group_attributes: empty ldap attribute for %q", name)
		}
		mapping[name] = ldapName
	}
	return mapping, nil
}

func (m AttributeMapping) groupNameAttribute() string {
	if name := m.Attributes[attrName]; name != "" {
		return name
	}
	return groupNameAttribute
}

// GroupAttributes は Group の検索で要求する属性である。
func GroupAttributes(dialect Dialect, mapping AttributeMapping) []string {
	return []string{externalIDAttribute(dialect), mapping.groupNameAttribute(), groupMemberAttribute}
}

// IDAttributes は、メンバーの DN を外部の不変 ID へ写す表を作るために User の検索で要求する属性である。
func IDAttributes(dialect Dialect) []string {
	return []string{externalIDAttribute(dialect)}
}

func externalIDAttribute(dialect Dialect) string {
	if dialect == ActiveDirectory {
		return adObjectGUID
	}
	return openLDAPEntryUUID
}

// ExternalID はエントリの外部の不変 ID を返す。AD の objectGUID は標準の base64 にする。
func ExternalID(dialect Dialect, entry Entry) (string, bool) {
	raw, ok := entry.first(externalIDAttribute(dialect))
	switch {
	case !ok:
		return "", false
	case dialect == ActiveDirectory:
		if len(raw) != 16 {
			return "", false
		}
		return base64.StdEncoding.EncodeToString(raw), true
	default:
		return string(raw), len(raw) > 0
	}
}

// NormalizeDN は、識別名を大文字と小文字、RDN の区切りの後の空白を区別せずに比べる形にする。
func NormalizeDN(dn string) string {
	parts := strings.Split(dn, ",")
	for i := range parts {
		parts[i] = strings.ToLower(strings.TrimSpace(parts[i]))
	}
	return strings.Join(parts, ",")
}

// MapGroupEntry はグループのエントリを Group の項目へ写す。member の DN は members で外部の
// 不変 ID へ写し、表にない DN を落とす (REQ-DIRECTORYCONNECTOR-009)。
func MapGroupEntry(dialect Dialect, mapping AttributeMapping, entry Entry, members map[string]string) (GroupItem, error) {
	externalID, ok := ExternalID(dialect, entry)
	if !ok {
		return GroupItem{}, &IncompleteEntryError{DN: entry.DN, Attribute: externalIDAttribute(dialect)}
	}
	nameAttribute := mapping.groupNameAttribute()
	name, ok := entry.first(nameAttribute)
	if !ok || strings.TrimSpace(string(name)) == "" {
		return GroupItem{}, &IncompleteEntryError{DN: entry.DN, Attribute: nameAttribute}
	}
	groupName := mapping.transform(attrName, string(name))
	if strings.TrimSpace(groupName) == "" {
		return GroupItem{}, fmt.Errorf("ldap entry %q: group name transform produced an empty name", entry.DN)
	}
	item := GroupItem{ExternalID: externalID, Name: groupName, Members: []string{}}
	seen := map[string]bool{}
	for _, attribute := range entry.Attributes {
		if !strings.EqualFold(attribute.Name, groupMemberAttribute) {
			continue
		}
		for _, dn := range attribute.Values {
			id, known := members[NormalizeDN(string(dn))]
			if known && !seen[id] {
				seen[id] = true
				item.Members = append(item.Members, id)
			}
		}
	}
	return item, nil
}

// GroupBatcher は Group の項目を読んだ順にバッチへ詰める (REQ-DIRECTORYCONNECTOR-009)。一つのバッチは
// 100 件以下、メンバーの参照の和が 1,000 件以下、符号化した項目の和が MaxBatchBytes 以下である。収まらない
// メンバーを持つ Group は、同じ外部の不変 ID と名前の項目にメンバーを分ける。分けた項目はどれも上限まで
// 詰めてあるので、次の項目は別のバッチに入り、同じバッチに同じ Group は二度入らない。
type GroupBatcher struct {
	current []GroupItem
	members int
	bytes   int
}

// Add は項目を詰め、満ちたバッチを詰めた順に返す。
func (b *GroupBatcher) Add(item GroupItem) [][]GroupItem {
	var full [][]GroupItem
	for _, piece := range splitGroup(item) {
		size := encodedSize(piece)
		if len(b.current) == MaxBatchItems || b.members+len(piece.Members) > MaxBatchMembers || b.bytes+size > MaxBatchBytes {
			if batch := b.Flush(); batch != nil {
				full = append(full, batch)
			}
		}
		b.current = append(b.current, piece)
		b.members += len(piece.Members)
		b.bytes += size
	}
	return full
}

// Flush は詰めかけのバッチを返して空にする。項目がなければ nil を返す。
func (b *GroupBatcher) Flush() []GroupItem {
	batch := b.current
	b.current, b.members, b.bytes = nil, 0, 0
	return batch
}

// splitGroup は、一つのバッチに収まる大きさの項目に Group を分ける。メンバーのない Group も一つの項目にする。
func splitGroup(item GroupItem) []GroupItem {
	base := encodedSize(GroupItem{ExternalID: item.ExternalID, Name: item.Name, Members: []string{}})
	var pieces []GroupItem
	piece := GroupItem{ExternalID: item.ExternalID, Name: item.Name, Members: []string{}}
	size := base
	for _, member := range item.Members {
		memberSize := encodedSize(member)
		if len(piece.Members) == MaxBatchMembers || (len(piece.Members) > 0 && size+memberSize > MaxBatchBytes) {
			pieces = append(pieces, piece)
			piece = GroupItem{ExternalID: item.ExternalID, Name: item.Name, Members: []string{}}
			size = base
		}
		piece.Members = append(piece.Members, member)
		size += memberSize
	}
	return append(pieces, piece)
}

// encodedSize は JSON に符号化した長さに、配列の区切りの 1 バイトを足した値である。
func encodedSize(value any) int {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err) // 文字列だけの値は常に符号化できる。
	}
	return len(encoded) + 1
}
