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
	"sync/atomic"
	"testing"
)

// Pool は、一度生成した鍵を順番に並べて持つ。ゼロ値のまま使える。
// 鍵が重なってはならない相手どうしは、別の Pool を使う。
type Pool struct {
	mu        sync.Mutex
	generated []*rsa.PrivateKey
}

// Source は鍵の供給元を返す。一つの供給元は呼び出しごとに別の鍵を返し、別の供給元は同じ鍵を同じ順に返す。
// 鍵は、どれかの供給元が初めて求めたときにだけ生成する。
func (p *Pool) Source() func() (*rsa.PrivateKey, error) {
	var next atomic.Int64
	return func() (*rsa.PrivateKey, error) { return p.at(int(next.Add(1) - 1)) }
}

func (p *Pool) at(index int) (*rsa.PrivateKey, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.generated) <= index {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, err
		}
		p.generated = append(p.generated, key)
	}
	return p.generated[index], nil
}

var (
	shared Pool
	mu     sync.Mutex
	// used は、最上位のテストごとに、渡した鍵の数を持つ。
	used = map[string]int{}
)

// Key は 2048 ビットの鍵を返す。一つの最上位のテストの中では、サブテストを含めて毎回別の鍵を返すので、
// 正しい鍵と別の鍵を比べるテストでも使える。テストの間では同じ鍵を使い回す。
func Key(tb testing.TB) *rsa.PrivateKey {
	tb.Helper()
	root, _, _ := strings.Cut(tb.Name(), "/")
	mu.Lock()
	index := used[root]
	used[root]++
	mu.Unlock()
	key, err := shared.at(index)
	if err != nil {
		tb.Fatal(err)
	}
	return key
}
