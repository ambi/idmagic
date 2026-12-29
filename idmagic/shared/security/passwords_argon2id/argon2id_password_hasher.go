// Package crypto: Layer 4 - Adapter Layer (crypto: Argon2id password hasher)
//
// golang.org/x/crypto/argon2 の IDKey を用い、OWASP 2024 推奨パラメータ
// (m=19456 KiB, t=2, p=1, keyLen=32, saltLen=16) で PHC 形式の文字列を生成する。
// 形式は Bun.password と相互運用可能:
//
//	$argon2id$v=19$m=19456,t=2,p=1$<base64-salt>$<base64-hash>
//
// Verify は PHC 文字列に埋め込まれたパラメータでデコードするため、将来パラメータを
// 更新しても旧 hash と互換性を保つ（hash 側だけ新パラメータで再生成すればよい）。
package passwords_argon2id

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	owaspMemoryCostKiB uint32 = 19456
	owaspTimeCost      uint32 = 2
	owaspParallelism   uint8  = 1
	keyLen             uint32 = 32
	saltLen                   = 16

	// argon2.IDKey は t < 1 と p < 1 でパニックし、m が大きいとその分だけメモリを確保する。
	// 保存済みハッシュから読んだ値をそのまま渡すと、壊れた 1 行が検証経路をパニックさせるか
	// メモリを食い潰す。復号の時点で範囲に収める。
	maxMemoryCostKiB uint32 = 1 << 20 // 1 GiB
	maxTimeCost      uint32 = 16
	maxParallelism   uint8  = 16

	// keyLen が 0 だと argon2 は内部で nil の blake2b digest を掴んで segfault する。
	// salt と digest の長さも復号の時点で範囲に収める。
	minSaltLen   = 8
	maxSaltLen   = 64
	minDigestLen = 16
	maxDigestLen = 64
)

type Argon2idPasswordHasher struct {
	MemoryCost  uint32
	TimeCost    uint32
	Parallelism uint8
}

func NewArgon2idPasswordHasher() *Argon2idPasswordHasher {
	return &Argon2idPasswordHasher{
		MemoryCost:  owaspMemoryCostKiB,
		TimeCost:    owaspTimeCost,
		Parallelism: owaspParallelism,
	}
}

func (h *Argon2idPasswordHasher) Hash(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("argon2id: read salt: %w", err)
	}
	params := argon2idParams{memoryCost: h.MemoryCost, timeCost: h.TimeCost, parallelism: h.Parallelism}
	return encodePHC(password, params, salt, keyLen), nil
}

func (h *Argon2idPasswordHasher) HashWithSaltOf(password, encoded string) (string, error) {
	params, salt, digest, err := decodePHC(encoded)
	if err != nil {
		return "", err
	}
	// len(digest) は decodePHC が maxDigestLen 以下に収めているので MaxUint32 を超えない。
	return encodePHC(password, params, salt, uint32(len(digest))), nil //nolint:gosec // len bound by maxDigestLen
}

func encodePHC(password string, p argon2idParams, salt []byte, digestLen uint32) string {
	digest := argon2.IDKey([]byte(password), salt, p.timeCost, p.memoryCost, p.parallelism, digestLen)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		p.memoryCost, p.timeCost, p.parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(digest),
	)
}

func (h *Argon2idPasswordHasher) Verify(password, encoded string) (bool, error) {
	params, salt, digest, err := decodePHC(encoded)
	if err != nil {
		return false, err
	}
	// len(digest) は decodePHC が maxDigestLen 以下に収めているので MaxUint32 を超えない。
	candidate := argon2.IDKey([]byte(password), salt, params.timeCost, params.memoryCost, params.parallelism, uint32(len(digest))) //nolint:gosec // len bound by maxDigestLen
	return subtle.ConstantTimeCompare(candidate, digest) == 1, nil
}

type argon2idParams struct {
	memoryCost  uint32
	timeCost    uint32
	parallelism uint8
}

// validate は argon2 へ渡す前にコストを範囲へ収める。範囲外は検証失敗として扱い、
// ライブラリのパニックにも過大な確保にも到達させない。
func (p argon2idParams) validate() error {
	switch {
	case p.timeCost < 1 || p.timeCost > maxTimeCost:
		return fmt.Errorf("argon2id: time cost %d out of range", p.timeCost)
	case p.parallelism < 1 || p.parallelism > maxParallelism:
		return fmt.Errorf("argon2id: parallelism %d out of range", p.parallelism)
	case p.memoryCost < 8*uint32(p.parallelism) || p.memoryCost > maxMemoryCostKiB:
		return fmt.Errorf("argon2id: memory cost %d out of range", p.memoryCost)
	}
	return nil
}

// decodePHC は $argon2id$v=19$m=...,t=...,p=...$<b64salt>$<b64hash> 形式を解く。
func decodePHC(encoded string) (argon2idParams, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	// 先頭が空文字なので 6 要素: ["", "argon2id", "v=19", "m=...,t=...,p=...", salt, hash]
	if len(parts) != 6 {
		return argon2idParams{}, nil, nil, errors.New("argon2id: malformed PHC string")
	}
	if parts[1] != "argon2id" {
		return argon2idParams{}, nil, nil, fmt.Errorf("argon2id: unexpected algorithm %q", parts[1])
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return argon2idParams{}, nil, nil, fmt.Errorf("argon2id: parse version: %w", err)
	}
	if version != argon2.Version {
		return argon2idParams{}, nil, nil, fmt.Errorf("argon2id: unsupported version %d", version)
	}
	var p argon2idParams
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memoryCost, &p.timeCost, &p.parallelism); err != nil {
		return argon2idParams{}, nil, nil, fmt.Errorf("argon2id: parse params: %w", err)
	}
	if err := p.validate(); err != nil {
		return argon2idParams{}, nil, nil, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return argon2idParams{}, nil, nil, fmt.Errorf("argon2id: decode salt: %w", err)
	}
	digest, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return argon2idParams{}, nil, nil, fmt.Errorf("argon2id: decode digest: %w", err)
	}
	if len(salt) < minSaltLen || len(salt) > maxSaltLen {
		return argon2idParams{}, nil, nil, fmt.Errorf("argon2id: salt length %d out of range", len(salt))
	}
	if len(digest) < minDigestLen || len(digest) > maxDigestLen {
		return argon2idParams{}, nil, nil, fmt.Errorf("argon2id: digest length %d out of range", len(digest))
	}
	return p, salt, digest, nil
}
