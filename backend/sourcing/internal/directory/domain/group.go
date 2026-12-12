package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Group のバッチの上限 (REQ-SOURCING-030)。
const (
	MaxBatchMembers            = 1000
	MaxGroupNameLength         = 100
	ItemErrorGroupNameConflict = "group_name_conflict"
)

// ItemKind は項目が User か Group かを表す。
type ItemKind string

const (
	KindUser  ItemKind = "user"
	KindGroup ItemKind = "group"
)

// GroupItem は Connector が送る Group の一件である。メンバーの多い Group は、同じ ExternalID の
// 項目を複数のバッチに分けて送り、一つの実行で送った Members の和を直接のメンバーとする。
type GroupItem struct {
	ExternalID string   `json:"external_id"`
	Deleted    bool     `json:"deleted"`
	Name       string   `json:"name"`
	Members    []string `json:"members"`
}

// TrimmedName は IdManagement が保存する名前と同じく前後の空白を除いた名前を返す。
func (g GroupItem) TrimmedName() string { return strings.TrimSpace(g.Name) }

// ValidateGroupBatch は、どの項目も適用する前にバッチの形を検査する。
func ValidateGroupBatch(batchID string, items []GroupItem) error {
	if err := validateBatchShape(batchID, len(items)); err != nil {
		return err
	}
	seen := make(map[string]bool, len(items))
	members := 0
	for _, item := range items {
		if err := validateExternalID(item.ExternalID, seen); err != nil {
			return err
		}
		if item.Deleted {
			continue
		}
		if name := item.TrimmedName(); name == "" || utf8.RuneCountInString(name) > MaxGroupNameLength {
			return fmt.Errorf("%w: name must be 1 to %d characters unless the item is deleted", ErrInvalidBatch, MaxGroupNameLength)
		}
		inItem := make(map[string]bool, len(item.Members))
		for _, member := range item.Members {
			if member == "" || utf8.RuneCountInString(member) > MaxExternalIDLength {
				return fmt.Errorf("%w: a member must be 1 to %d characters", ErrInvalidBatch, MaxExternalIDLength)
			}
			if inItem[member] {
				return fmt.Errorf("%w: member %q appears twice in one item", ErrInvalidBatch, member)
			}
			inItem[member] = true
		}
		members += len(item.Members)
	}
	if members > MaxBatchMembers {
		return fmt.Errorf("%w: a batch carries at most %d members", ErrInvalidBatch, MaxBatchMembers)
	}
	return nil
}

// GroupBatchDigest は、同じ ID の再送が同じ項目を持つかを比べる値を返す。User のバッチと
// 同じ ID で送られた Group のバッチを別の項目として扱うよう、種類を含めて計算する。
func GroupBatchDigest(items []GroupItem) string {
	normalized := make([]GroupItem, len(items))
	for n, item := range items {
		normalized[n] = item
		if normalized[n].Members == nil {
			normalized[n].Members = []string{}
		}
	}
	encoded, err := json.Marshal(struct {
		Kind  ItemKind    `json:"kind"`
		Items []GroupItem `json:"items"`
	}{KindGroup, normalized})
	if err != nil {
		panic(err) // 文字列と真偽値だけの構造体は常に符号化できる。
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

// GroupDeleteCandidate は、完全な再同期に現れず削除を保留した Group である。
type GroupDeleteCandidate struct {
	GroupID    string `json:"group_id"`
	ExternalID string `json:"external_id"`
	Done       bool   `json:"done"`
}
