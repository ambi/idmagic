// Package common_passwords は、パスワードを決めるときに拒否する、よくあるパスワードの辞書である。
// 出典と作り方は README.md に書いてある。
package common_passwords

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"strings"
	"sync"
)

//go:embed common_passwords.txt.gz
var compressed []byte

// 展開した一覧は数 MiB を占めるので、パスワードを初めて決めるときまで展開しない。
var load = sync.OnceValue(func() map[string]struct{} {
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		panic("common_passwords: embedded dictionary is corrupt: " + err.Error())
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		panic("common_passwords: embedded dictionary is corrupt: " + err.Error())
	}
	words := make(map[string]struct{}, bytes.Count(raw, []byte("\n")))
	for word := range strings.Lines(string(raw)) {
		words[strings.TrimSuffix(word, "\n")] = struct{}{}
	}
	return words
})

// Contains は、大文字と小文字を区別せずに password が辞書にあるかを返す。
func Contains(password string) bool {
	_, found := load()[strings.ToLower(password)]
	return found
}
