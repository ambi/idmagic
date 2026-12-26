// Package textlimit は、文字列の長さの上限の検査と、IdMagic と MCP Gateway の両方が課す上限を持つ。
// 上限の数の根拠は docs/design/application/api-guidelines.md の「文字列長の上限」にある。
package textlimit

import (
	"fmt"
	"unicode/utf8"
)

const (
	// LengthProtocolMessageID は相手のプロトコルメッセージが名乗る ID のコードポイント数の上限。
	// SAML の AuthnRequest / Response の ID、DPoP proof と client assertion の jti。
	// いずれの標準も長さを定めていない。
	LengthProtocolMessageID = 256
	// BytesProtocolMessageID は同じ ID のバイト数の上限で、索引の鍵に収めるために課す。
	BytesProtocolMessageID = 256
)

// LengthError は文字列フィールドが長さの制約に違反したことを表す。解析はできた
// 内容が業務規則に違反する場合なので、HTTP 層はこれを 422 に写像する。長さ以外の
// 検証失敗は素の error のままにして、保存済みデータの破損がサーバの不具合として
// 扱われる余地を残す。
type LengthError struct{ message string }

// NewLengthError は、複数の違反をまとめるなど、文面を組み立てた側が違反を作る。
func NewLengthError(message string) *LengthError { return &LengthError{message: message} }

func (e *LengthError) Error() string { return e.message }

// IsFieldLengthViolation は support_http の構造的インターフェースが照合する目印。
// import の向きを共有ライブラリから HTTP へ作らないためのもので、値そのものに意味はない。
func (e *LengthError) IsFieldLengthViolation() bool { return true }

// CheckMaxChars は契約の上限を課す。field には
// 公開契約の wire 名を渡す。上限内なら nil を返す。
func CheckMaxChars(field, value string, maximum int) error {
	actual := utf8.RuneCountInString(value)
	if actual <= maximum {
		return nil
	}
	return &LengthError{
		message: fmt.Sprintf("%s: must be at most %d characters, got %d", field, maximum, actual),
	}
}

// CheckMaxBytes は資源の上限を課す。field には
// 公開契約の wire 名を渡す。上限内なら nil を返す。
func CheckMaxBytes(field, value string, maximum int) error {
	actual := len(value)
	if actual <= maximum {
		return nil
	}
	return &LengthError{
		message: fmt.Sprintf("%s: must be at most %d bytes, got %d", field, maximum, actual),
	}
}

// CheckKeyString は索引の鍵の成分に契約の上限と資源の上限の両方を課す。
func CheckKeyString(field, value string, maxChars, maxBytes int) error {
	if err := CheckMaxChars(field, value, maxChars); err != nil {
		return err
	}
	return CheckMaxBytes(field, value, maxBytes)
}
