package testing_keys_test

import (
	"crypto/rsa"
	"sync"
	"testing"

	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
)

func take(t *testing.T, source func() (*rsa.PrivateKey, error), n int) []*rsa.PrivateKey {
	t.Helper()
	keys := make([]*rsa.PrivateKey, n)
	for index := range keys {
		key, err := source()
		if err != nil {
			t.Fatal(err)
		}
		keys[index] = key
	}
	return keys
}

// 一つの供給元は呼び出しごとに別の鍵を返し、別の供給元は同じ鍵を同じ順に使い回す。
// 一つの鍵置き場の中では鍵が重ならず、鍵置き場をまたいでは生成を一度で済ませる。
func TestSourceGivesDistinctKeysAndSourcesShareThem(t *testing.T) {
	first := take(t, testing_keys.Source(), 3)
	for i := range first {
		for j := i + 1; j < len(first); j++ {
			if first[i].Equal(first[j]) {
				t.Fatalf("one source returned the same key at %d and %d", i, j)
			}
		}
	}
	second := take(t, testing_keys.Source(), 4)
	for index := range first {
		if second[index] != first[index] {
			t.Fatalf("a new source generated key %d again instead of reusing it", index)
		}
	}
}

// 並行するテストが同時に供給元を作り、鍵を取り出しても、各供給元の中で鍵が重ならない。
func TestSourcesAreSafeForParallelTests(t *testing.T) {
	var wg sync.WaitGroup
	results := make([][]*rsa.PrivateKey, 8)
	for index := range results {
		wg.Go(func() {
			source := testing_keys.Source()
			keys := make([]*rsa.PrivateKey, 3)
			for k := range keys {
				key, err := source()
				if err != nil {
					t.Error(err)
					return
				}
				keys[k] = key
			}
			results[index] = keys
		})
	}
	wg.Wait()
	for _, keys := range results {
		if keys[0] == keys[1] || keys[1] == keys[2] || keys[0] == keys[2] {
			t.Fatal("a source returned the same key twice under parallel use")
		}
	}
}
