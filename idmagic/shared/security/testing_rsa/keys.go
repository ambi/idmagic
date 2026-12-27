// Package testing_rsa は、クライアントや外部の相手の役を演じるテストに、生成済みの RSA の鍵を使い回して渡す。
//
// 2048 ビットの RSA の鍵生成は素数の探索に時間がかかり、テストごとに生成すると CPU 時間の大半を占める。
// IdMagic 自身の署名鍵には signingkeys の testing_keys を使う。
package testing_rsa

import (
	"crypto/rand"
	"crypto/rsa"
	"strings"
	"sync"
	"testing"
)

var (
	mu        sync.Mutex
	generated []*rsa.PrivateKey
	// used は、最上位のテストごとに、渡した鍵の数を持つ。
	used = map[string]int{}
)

// Key は 2048 ビットの鍵を返す。一つの最上位のテストの中では、サブテストを含めて毎回別の鍵を返すので、
// 正しい鍵と別の鍵を比べるテストでも使える。テストの間では同じ鍵を使い回す。
func Key(tb testing.TB) *rsa.PrivateKey {
	tb.Helper()
	root, _, _ := strings.Cut(tb.Name(), "/")
	mu.Lock()
	defer mu.Unlock()
	index := used[root]
	used[root]++
	for len(generated) <= index {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			tb.Fatal(err)
		}
		generated = append(generated, key)
	}
	return generated[index]
}
