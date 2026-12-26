// Package ports は、サインインのリスクの算出が読む見慣れた性質と、管理者が確認するリスクのある
// サインインの保存の契約を持つ。
package ports

import (
	"context"
	"time"
)

// PropertyKind は見慣れた性質の種類。
type PropertyKind string

const (
	PropertyDevice  PropertyKind = "device"
	PropertyNetwork PropertyKind = "network"
)

// FamiliarProperty は記録する性質の一件。値はテナントのソルト付きのハッシュで、生の識別子と IP を持たない。
type FamiliarProperty struct {
	Kind      PropertyKind
	ValueHash string
}

// PropertyHashes は、一回のサインインの性質のハッシュである。得られなかった性質は空にする。
type PropertyHashes struct {
	Device  string
	Network string
}

// Properties は、空でないハッシュを見慣れた性質にする。
func (h PropertyHashes) Properties() []FamiliarProperty {
	properties := make([]FamiliarProperty, 0, 2)
	for _, property := range []FamiliarProperty{
		{Kind: PropertyDevice, ValueHash: h.Device},
		{Kind: PropertyNetwork, ValueHash: h.Network},
	} {
		if property.ValueHash != "" {
			properties = append(properties, property)
		}
	}
	return properties
}

// Familiarity は一次認証の時点の照合の結果である。
type Familiarity struct {
	// HasHistory は since 以降に使われた性質を User が一件でも持つか。
	HasHistory      bool
	DeviceFamiliar  bool
	NetworkFamiliar bool
}

// FamiliarPropertyRepository は User ごとの見慣れたサインインの性質の記録である。
type FamiliarPropertyRepository interface {
	// Familiarity は since 以降に使われた性質だけを見慣れたものとして照合する。空のハッシュは
	// 見慣れないものとして扱う。
	Familiarity(ctx context.Context, tenantID, userID string, hashes PropertyHashes, since time.Time) (Familiarity, error)
	// Remember は性質を seenAt で記録し、既にあれば最後の利用の時刻だけを進める。種類ごとに
	// 最後の利用の新しい limit 件を残し、それより古いものを消す。
	Remember(ctx context.Context, tenantID, userID string, properties []FamiliarProperty, seenAt time.Time, limit int) error
	// DeleteIdleBefore は cutoff より前にしか使われていない性質を消す。保持期間の掃除が呼ぶ。
	DeleteIdleBefore(ctx context.Context, cutoff time.Time) (int64, error)
}
