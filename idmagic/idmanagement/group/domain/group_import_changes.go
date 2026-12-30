package domain

import (
	"maps"
	"reflect"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

// ApplyImportedChanges は、取り込みの計画が before から after へ変えた項目だけを current に当てる。
// 計画は取り込みの開始時の値から作るので、変えない項目は、その後に確定した current の値を保つ。
func ApplyImportedChanges(current *Group, before, after Group) {
	setIfChanged(&current.Name, before.Name, after.Name)
	setIfChanged(&current.Description, before.Description, after.Description)
	setIfChanged(&current.Email, before.Email, after.Email)
	setIfChanged(&current.Roles, before.Roles, after.Roles)
	merged := maps.Clone(current.Attributes)
	if merged == nil {
		merged = map[string]userdomain.AttributeValue{}
	}
	for key, value := range after.Attributes {
		if old, ok := before.Attributes[key]; !ok || !reflect.DeepEqual(old, value) {
			merged[key] = value
		}
	}
	for key := range before.Attributes {
		if _, ok := after.Attributes[key]; !ok {
			delete(merged, key)
		}
	}
	current.Attributes = merged
	current.UpdatedAt = after.UpdatedAt
}

func setIfChanged[T any](current *T, before, after T) {
	if !reflect.DeepEqual(before, after) {
		*current = after
	}
}
