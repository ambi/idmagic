package bootstrap

import (
	"fmt"
	"os"

	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_openbao"
)

// selectMasterKeyProvider は cfg.DataKeyProvider でマスター鍵の提供元を選ぶ。
//   - openbao: OpenBao Transit。
//   - static: DATA_MASTER_KEYSET_FILE の鍵セット。読めなければ起動を拒否し、
//     鍵を生成して続行しない (REQ-DATAKEYS-012)。
//
// LoadSharedConfig が未設定を拒否するので、プロセスの中で鍵を生成する経路はない
// (REQ-DATAKEYS-011)。
func selectMasterKeyProvider(cfg SharedConfig) (envelope_crypto.MasterKeyProvider, error) {
	switch cfg.DataKeyProvider {
	case "openbao":
		engine := envelope_openbao.NewHTTPTransitEngine(cfg.OpenBaoAddr, cfg.OpenBaoToken.Value(), cfg.OpenBaoTransitMount)
		tracing.Client("data_key_transit", engine.Client)
		return envelope_openbao.NewOpenBaoMasterKeyProvider(engine, cfg.OpenBaoDataKeyPrefix), nil
	case "static":
		keysetJSON, err := os.ReadFile(cfg.DataMasterKeysetFile)
		if err != nil {
			return nil, fmt.Errorf("DATA_MASTER_KEYSET_FILE: %w", err)
		}
		provider, err := envelope_cleartext.NewKeysetMasterKeyProvider(keysetJSON)
		if err != nil {
			return nil, fmt.Errorf("DATA_MASTER_KEYSET_FILE: %w", err)
		}
		return provider, nil
	default:
		return nil, fmt.Errorf("DATA_KEY_PROVIDER: unsupported master key provider %q", cfg.DataKeyProvider)
	}
}
