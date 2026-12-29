package jsonobject

import (
	"bytes"
	"encoding/json"
	"unicode/utf8"
)

// ValidText は、JSON の文書のどの文字列にも、PostgreSQL が保存も照会もできない NUL 文字と不正な UTF-8 が
// ないかを返す。解析できない文書は、形式の誤りを呼び出し側が自分の形で返せるように true とする。
func ValidText(document []byte) bool {
	// JSON のデコーダーは不正な UTF-8 を U+FFFD に置き換えるので、復号の前に確かめる。
	if !utf8.Valid(document) {
		return false
	}
	// NUL 文字は JSON では \u0000 とだけ書ける。含まなければ解析し直さない。
	if !bytes.Contains(document, []byte(`\u0000`)) {
		return true
	}
	decoder := json.NewDecoder(bytes.NewReader(document))
	for {
		token, err := decoder.Token()
		if err != nil {
			return true
		}
		if text, ok := token.(string); ok && bytes.IndexByte([]byte(text), 0) >= 0 {
			return false
		}
	}
}
