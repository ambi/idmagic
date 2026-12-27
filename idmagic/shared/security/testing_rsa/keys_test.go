package testing_rsa_test

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/security/testing_rsa"
)

// namedTest は、別の最上位のテストの名前で鍵を求める。
type namedTest struct {
	testing.TB
	name string
}

func (n namedTest) Name() string { return n.name }

// 一つのテストの中では、サブテストで求めても鍵が重ならず、別のテストは生成済みの鍵を使い回す。
func TestKeyIsDistinctWithinATestAndReusedAcrossTests(t *testing.T) {
	first := testing_rsa.Key(namedTest{t, "TestA"})
	if testing_rsa.Key(namedTest{t, "TestA"}).Equal(first) {
		t.Fatal("the same test received the same key twice")
	}
	if testing_rsa.Key(namedTest{t, "TestA/sub"}).Equal(first) {
		t.Fatal("a subtest received the key of its parent")
	}
	if testing_rsa.Key(namedTest{t, "TestB"}) != first {
		t.Fatal("another test generated a key instead of reusing one")
	}
}
