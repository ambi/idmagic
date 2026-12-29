package common_passwords

import (
	"strings"
	"testing"
)

func TestEmbeddedDictionaryIsUsable(t *testing.T) {
	words := load()
	if len(words) < 40_000 {
		t.Fatalf("辞書が %d 件しかない", len(words))
	}
	for word := range words {
		if len(word) < 12 || word != strings.ToLower(word) || strings.Contains(word, "@") {
			t.Fatalf("README の作り方に合わない語がある: %q", word)
		}
	}
	if !Contains("QwertyQwerty") || Contains("river-basalt-stone-42") {
		t.Fatal("辞書との一致の判定が誤っている")
	}
}
