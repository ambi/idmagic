// Package envelope_cleartext: Layer 4 - Adapter Layer (technical shared adapter)
//
// CleartextMasterKeyProvider は Tink の平文の鍵セットで DEK をラップする
// envelope_crypto.MasterKeyProvider である。鍵セットの出どころは二つある。
//   - NewCleartextMasterKeyProvider: プロセスの中で起動のたびに生成し、どこにも
//     保存しない。DEK を永続化しない構成 (PERSISTENCE=memory) 専用である。
//   - NewKeysetMasterKeyProvider: 運用者が渡す鍵セットのファイル
//     (DATA_KEY_PROVIDER=static)。同じファイルを読むプロセスどうしは、再起動を
//     またいでも互いのラップした DEK を開ける (REQ-DATAKEYS-012)。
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
	ephemeralMasterKeyID = "cleartext-dev"
	keysetMasterKeyID    = "static"
)

type CleartextMasterKeyProvider struct {
	primitive tink.AEAD
	// masterKeyID はラップした DEK とともに保存され、別の提供元がラップした
	// DEK を取り違えて開こうとしないための目印になる。
	masterKeyID string
	provider    string
}

func NewCleartextMasterKeyProvider() (*CleartextMasterKeyProvider, error) {
	handle, err := keyset.NewHandle(aead.AES256GCMKeyTemplate())
	if err != nil {
		return nil, fmt.Errorf("envelope_cleartext: generate master key: %w", err)
	}
	return newProvider(handle, ephemeralMasterKeyID, "tink_cleartext")
}

// NewKeysetMasterKeyProvider は Tink の JSON 形式の平文の鍵セットから提供元を作る。
// 主鍵でラップし、鍵セットにあるどの鍵でラップした DEK も開く (Tink が暗号文の
// 接頭辞から鍵を選ぶ)。読めない入力は拒否し、鍵を生成して代わりにすることはしない。
func NewKeysetMasterKeyProvider(keysetJSON []byte) (*CleartextMasterKeyProvider, error) {
	if len(bytes.TrimSpace(keysetJSON)) == 0 {
		return nil, errors.New("envelope_cleartext: master keyset is empty")
	}
	handle, err := insecurecleartextkeyset.Read(keyset.NewJSONReader(bytes.NewReader(keysetJSON)))
	if err != nil {
		return nil, fmt.Errorf("envelope_cleartext: read master keyset: %w", err)
	}
	return newProvider(handle, keysetMasterKeyID, "static_keyset")
}

// GenerateKeysetJSON は NewKeysetMasterKeyProvider が読む形の、AES-256-GCM の
// 鍵を一つ持つ新しい鍵セットを返す。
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

func newProvider(handle *keyset.Handle, masterKeyID, provider string) (*CleartextMasterKeyProvider, error) {
	primitive, err := aead.New(handle)
	if err != nil {
		return nil, fmt.Errorf("envelope_cleartext: build aead primitive: %w", err)
	}
	return &CleartextMasterKeyProvider{primitive: primitive, masterKeyID: masterKeyID, provider: provider}, nil
}

func (p *CleartextMasterKeyProvider) WrapDataKey(_ context.Context, tenantID string, plaintextDEK []byte) ([]byte, string, error) {
	wrapped, err := p.primitive.Encrypt(plaintextDEK, wrapAAD(tenantID))
	if err != nil {
		return nil, "", fmt.Errorf("envelope_cleartext: wrap data key: %w", err)
	}
	return wrapped, p.masterKeyID, nil
}

func (p *CleartextMasterKeyProvider) UnwrapDataKey(_ context.Context, tenantID string, wrapped []byte, gotMasterKeyID string) ([]byte, error) {
	if gotMasterKeyID != p.masterKeyID {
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
	return p.provider
}

func wrapAAD(tenantID string) []byte {
	return fmt.Appendf(nil, "idmagic:datakeys:master:cleartext:%s", tenantID)
}
