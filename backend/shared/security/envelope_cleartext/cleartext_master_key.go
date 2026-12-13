// Package envelope_cleartext: Layer 4 - Adapter Layer (technical shared adapter)
//
// CleartextMasterKeyProvider は、運用者が渡す Tink の平文の鍵セット
// (DATA_KEY_PROVIDER=static) で DEK をラップする envelope_crypto.MasterKeyProvider
// である。同じ鍵セットを読むプロセスどうしは、再起動をまたいでも互いのラップした
// DEK を開ける (REQ-DATAKEYS-012)。プロセスの中でマスター鍵を生成して使う経路は
// 持たない (REQ-DATAKEYS-011)。
package envelope_cleartext

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/tink-crypto/tink-go/v2/aead"
	"github.com/tink-crypto/tink-go/v2/insecurecleartextkeyset"
	"github.com/tink-crypto/tink-go/v2/keyset"
	"github.com/tink-crypto/tink-go/v2/tink"

	"github.com/ambi/idmagic/backend/shared/security/envelope_crypto"
)

const (
	// masterKeyID はラップした DEK とともに保存され、別の提供元がラップした DEK を
	// 取り違えて開こうとしないための目印になる。鍵セットのどの鍵でラップしたかは、
	// Tink が暗号文の接頭辞で識別する。
	masterKeyID  = "static-keyset"
	providerName = "static"
)

type CleartextMasterKeyProvider struct {
	primitive tink.AEAD
}

// NewKeysetMasterKeyProvider は Tink の JSON 形式の平文の鍵セットから提供元を作る。
// 主鍵でラップし、鍵セットにあるどの鍵でラップした DEK も開く。読めない入力は
// 拒否し、鍵を生成して代わりにすることはしない。
func NewKeysetMasterKeyProvider(keysetJSON []byte) (*CleartextMasterKeyProvider, error) {
	if len(bytes.TrimSpace(keysetJSON)) == 0 {
		return nil, errors.New("envelope_cleartext: master keyset is empty")
	}
	handle, err := insecurecleartextkeyset.Read(keyset.NewJSONReader(bytes.NewReader(keysetJSON)))
	if err != nil {
		return nil, fmt.Errorf("envelope_cleartext: read master keyset: %w", err)
	}
	primitive, err := aead.New(handle)
	if err != nil {
		return nil, fmt.Errorf("envelope_cleartext: build aead primitive: %w", err)
	}
	return &CleartextMasterKeyProvider{primitive: primitive}, nil
}

// GenerateKeysetJSON は NewKeysetMasterKeyProvider が読む形の、AES-256-GCM の
// 鍵を一つ持つ新しい鍵セットを返す。運用者が鍵ファイルを作るためのもので、
// 起動の経路からは呼ばない。
func GenerateKeysetJSON() ([]byte, error) {
	handle, err := keyset.NewHandle(aead.AES256GCMKeyTemplate())
	if err != nil {
		return nil, fmt.Errorf("envelope_cleartext: generate master keyset: %w", err)
	}
	var out bytes.Buffer
	if err := insecurecleartextkeyset.Write(handle, keyset.NewJSONWriter(&out)); err != nil {
		return nil, fmt.Errorf("envelope_cleartext: encode master keyset: %w", err)
	}
	return out.Bytes(), nil
}

func (p *CleartextMasterKeyProvider) WrapDataKey(_ context.Context, tenantID string, plaintextDEK []byte) ([]byte, string, error) {
	wrapped, err := p.primitive.Encrypt(plaintextDEK, wrapAAD(tenantID))
	if err != nil {
		return nil, "", fmt.Errorf("envelope_cleartext: wrap data key: %w", err)
	}
	return wrapped, masterKeyID, nil
}

func (p *CleartextMasterKeyProvider) UnwrapDataKey(_ context.Context, tenantID string, wrapped []byte, gotMasterKeyID string) ([]byte, error) {
	if gotMasterKeyID != masterKeyID {
		return nil, fmt.Errorf("%w: envelope_cleartext: unknown master key id %q", envelope_crypto.ErrDataKeyUnavailable, gotMasterKeyID)
	}
	plaintext, err := p.primitive.Decrypt(wrapped, wrapAAD(tenantID))
	if err != nil {
		return nil, fmt.Errorf("%w: envelope_cleartext: unwrap data key: %w", envelope_crypto.ErrDataKeyUnavailable, err)
	}
	return plaintext, nil
}

func (p *CleartextMasterKeyProvider) Healthy(_ context.Context) bool {
	return true
}

func (p *CleartextMasterKeyProvider) Provider() string {
	return providerName
}

func wrapAAD(tenantID string) []byte {
	return fmt.Appendf(nil, "idmagic:datakeys:master:cleartext:%s", tenantID)
}
