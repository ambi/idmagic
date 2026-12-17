package domain

// 人が承認した操作と、実行しようとする操作の照合 (REQ-OAUTH2-065)。ここは純粋な計算であり、
// 使用権の比較交換はストアが、実行と結果の記録はリソースサーバーが受け持つ。

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ambi/idmagic/backend/shared/protocol/jsonobject"
)

// ErrInvalidOperationParameters means the actual arguments have no single meaning to compare.
var ErrInvalidOperationParameters = errors.New("operation parameters are not a comparable JSON object")

// OperationBinding is the operation a resource server is about to execute.
type OperationBinding struct {
	DetailType string
	Location   string
	Action     string
	Identifier string
}

// ApprovalUse records which resource server and operation key hold the right to execute.
type ApprovalUse struct {
	KeyHash   string    `json:"key_hash"`
	ClaimedAt time.Time `json:"claimed_at"`
}

// ApprovedOperationMatch is the outcome of comparing an approval with an actual operation.
type ApprovedOperationMatch int

const (
	ApprovedOperationMatched ApprovedOperationMatch = iota
	ApprovedOperationMismatched
	ApprovedOperationExpired
)

// HashOperationKey scopes the key to the resource server, so that two servers using the
// same key never share a right, and keeps the plaintext out of storage.
func HashOperationKey(resourceServerClientID, operationKey string) string {
	sum := sha256.Sum256([]byte(strconv.Itoa(len(resourceServerClientID)) + ":" + resourceServerClientID + operationKey))
	return hex.EncodeToString(sum[:])
}

// CanonicalizeOperationParameters digests actual arguments. An empty input equals an empty
// object. Duplicate keys and numbers a float64 would round are refused: approved values are
// decoded as float64, so a rounded number could match an amount the human never saw.
func CanonicalizeOperationParameters(raw string) (string, error) {
	fields, err := DecodeStrictJSONObject(raw)
	if err != nil {
		return "", err
	}
	return DigestOperationFields(fields)
}

// DecodeStrictJSONObject reads a JSON object under the same refusals. An empty input is an empty object.
func DecodeStrictJSONObject(raw string) (map[string]any, error) {
	fields, err := jsonobject.DecodeStrict(raw)
	if err != nil {
		return nil, ErrInvalidOperationParameters
	}
	return fields, nil
}

// DigestOperationFields digests decoded fields independently of key order and whitespace.
func DigestOperationFields(fields map[string]any) (string, error) {
	return jsonobject.Digest(fields)
}

// OperationStartDigest は、評価が起票する操作の重複を見分ける digest である。明細の各要素を長さ付きで
// 連結し、区切り文字を含む値どうしを取り違えない。parametersDigest は CanonicalizeOperationParameters の結果である。
func OperationStartDigest(binding OperationBinding, parametersDigest string) string {
	var encoded strings.Builder
	for _, part := range []string{binding.DetailType, binding.Location, binding.Action, binding.Identifier, parametersDigest} {
		encoded.WriteString(strconv.Itoa(len(part)) + ":" + part)
	}
	sum := sha256.Sum256([]byte(encoded.String()))
	return hex.EncodeToString(sum[:])
}

// MatchApprovedOperation compares the approved details with the actual operation. An empty
// identifier or location never acts as a wildcard: the human approved one named target.
func MatchApprovedOperation(rec *ApprovalRequest, actual OperationBinding, digest string, now time.Time) ApprovedOperationMatch {
	if !now.Before(rec.ExpiresAt) {
		return ApprovedOperationExpired
	}
	for _, detail := range rec.AuthorizationDetails {
		if detail.Type != actual.DetailType || detail.Identifier == "" || detail.Identifier != actual.Identifier ||
			!slices.Contains(detail.Locations, actual.Location) || !slices.Contains(detail.Actions, actual.Action) {
			continue
		}
		approved, err := DigestOperationFields(detail.Fields)
		if err == nil && approved == digest {
			return ApprovedOperationMatched
		}
	}
	return ApprovedOperationMismatched
}
