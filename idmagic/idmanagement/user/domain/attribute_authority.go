package domain

import (
	"fmt"
	"reflect"
)

// AttributeWriteAuthority は、過去の値の書き込み元ではなく、上流に許す書き込みの範囲である。
type AttributeWriteAuthority string

const (
	AttributeAuthorityUpstream AttributeWriteAuthority = "upstream"
	AttributeAuthorityLocal    AttributeWriteAuthority = "local"
)

func (a AttributeWriteAuthority) Effective() AttributeWriteAuthority {
	if a == "" {
		return AttributeAuthorityUpstream
	}
	return a
}

// ValidateUpstreamAttributeChanges は、上流がローカル専用の値を変えることを拒否する。
// 投影済みの User はローカルの値も保持するため、同値の保持を禁止しない。
func ValidateUpstreamAttributeChanges(before, after map[string]AttributeValue, defs []UserAttributeDef) error {
	for _, def := range defs {
		if def.WriteAuthority != AttributeAuthorityLocal {
			continue
		}
		previous, had := before[def.Key]
		next, has := after[def.Key]
		if had != has || !reflect.DeepEqual(previous, next) {
			return fmt.Errorf("attribute %q is local-only", def.Key)
		}
	}
	return nil
}

func coreUserAttribute(key string) bool {
	switch key {
	case "id", "preferred_username", "name", "given_name", "family_name", "email", "email_verified":
		return true
	default:
		return false
	}
}
