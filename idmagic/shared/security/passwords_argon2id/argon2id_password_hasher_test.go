package passwords_argon2id

import (
	"strings"
	"testing"
)

func TestHashProducesPHCFormat(t *testing.T) {
	h := NewArgon2idPasswordHasher()
	encoded, err := h.Hash("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected PHC prefix: %s", encoded)
	}
	if strings.Count(encoded, "$") != 5 {
		t.Fatalf("expected 5 '$' separators, got %d in %s", strings.Count(encoded, "$"), encoded)
	}
}

func TestVerifyAcceptsMatchingPassword(t *testing.T) {
	h := NewArgon2idPasswordHasher()
	encoded, err := h.Hash("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	ok, err := h.Verify("correct-horse-battery-staple", encoded)
	if err != nil {
		t.Fatalf("verify errored: %v", err)
	}
	if !ok {
		t.Fatal("expected verify to accept the original password")
	}
}

func TestVerifyRejectsWrongPassword(t *testing.T) {
	h := NewArgon2idPasswordHasher()
	encoded, err := h.Hash("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	ok, err := h.Verify("wrong-password", encoded)
	if err != nil {
		t.Fatalf("verify errored: %v", err)
	}
	if ok {
		t.Fatal("expected verify to reject a wrong password")
	}
}

func TestHashProducesDistinctOutputsForSameInput(t *testing.T) {
	h := NewArgon2idPasswordHasher()
	a, err := h.Hash("same-input")
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	b, err := h.Hash("same-input")
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	if a == b {
		t.Fatal("expected distinct salts to yield distinct encoded hashes")
	}
}

func TestVerifyRejectsMalformedEncoding(t *testing.T) {
	h := NewArgon2idPasswordHasher()
	if _, err := h.Verify("any", "not-a-phc-string"); err == nil {
		t.Fatal("expected error for malformed PHC")
	}
}

// 一式が salt を共有する保存では、照合を「同じ salt で計算した文字列の一致」で行う。
func TestHashWithSaltOfReproducesTheSameStringOnlyForTheSamePassword(t *testing.T) {
	hasher := &Argon2idPasswordHasher{MemoryCost: 64, TimeCost: 1, Parallelism: 1}
	encoded, err := hasher.Hash("recovery-code")
	if err != nil {
		t.Fatal(err)
	}
	// パラメータも encoded から引き継ぐので、設定を変えた後でも照合できる。
	reconfigured := &Argon2idPasswordHasher{MemoryCost: 128, TimeCost: 2, Parallelism: 1}
	same, err := reconfigured.HashWithSaltOf("recovery-code", encoded)
	if err != nil || same != encoded {
		t.Fatalf("HashWithSaltOf = (%q, %v), want %q", same, err, encoded)
	}
	other, err := reconfigured.HashWithSaltOf("another-code", encoded)
	if err != nil || other == encoded {
		t.Fatalf("別の値が同じ文字列になった: (%q, %v)", other, err)
	}
	if ok, err := hasher.Verify("another-code", other); err != nil || !ok {
		t.Fatalf("Verify = (%v, %v), want true", ok, err)
	}
	if _, err := hasher.HashWithSaltOf("recovery-code", "not-a-phc-string"); err == nil {
		t.Fatal("PHC でない文字列を受け付けた")
	}
}
