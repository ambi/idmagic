package selfhost

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
)

// fieldCipher は配置先のマスター鍵でフィールドごとの DEK をラップする。
type fieldCipher struct {
	crypto envelope_crypto.EnvelopeCrypto
}

type sealedField struct {
	MasterKeyID string `json:"key"`
	WrappedKey  []byte `json:"wrapped_key"`
	Ciphertext  []byte `json:"ciphertext"`
}

func (c fieldCipher) Encrypt(ctx context.Context, tenant, recordContext, table, id, field, plaintext string) (int, []byte, error) {
	dek, err := c.crypto.GenerateDataKey(ctx)
	if err != nil {
		return 0, nil, err
	}
	defer clear(dek)
	wrapped, keyID, err := c.crypto.Wrap(ctx, tenant, dek)
	if err != nil {
		return 0, nil, err
	}
	aad := envelope_crypto.AAD{TenantID: tenant, Context: recordContext, Table: table, RecordID: id, Field: field}
	ciphertext, err := c.crypto.Encrypt(ctx, dek, aad, []byte(plaintext))
	if err != nil {
		return 0, nil, err
	}
	encoded, err := json.Marshal(sealedField{MasterKeyID: keyID, WrappedKey: wrapped, Ciphertext: ciphertext})
	return 1, encoded, err
}

func (c fieldCipher) Decrypt(ctx context.Context, tenant, recordContext, table, id, field string, version int, encoded []byte) (string, error) {
	if version != 1 {
		return "", errors.New("unknown upstream OAuth cipher version")
	}
	var sealed sealedField
	if err := json.Unmarshal(encoded, &sealed); err != nil {
		return "", err
	}
	dek, err := c.crypto.Unwrap(ctx, tenant, sealed.WrappedKey, sealed.MasterKeyID)
	if err != nil {
		return "", err
	}
	defer clear(dek)
	aad := envelope_crypto.AAD{TenantID: tenant, Context: recordContext, Table: table, RecordID: id, Field: field}
	plaintext, err := c.crypto.Decrypt(ctx, dek, aad, sealed.Ciphertext)
	return string(plaintext), err
}
