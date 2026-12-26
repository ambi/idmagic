package keys_memory_test

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_memory"
	contract "github.com/ambi/idmagic/idmagic/signingkeys/internal/testing_contract"
)

//spec:covers REQ-SIGNINGKEYS-006: メモリの提供元の準備、切り替えと並行要求は共有契約を満たすこと。
func TestPreparedKeyContract(t *testing.T) {
	contract.Run(t, memoryFixture)
}

//spec:covers REQ-SIGNINGKEYS-003: メモリの提供元のスコープの列挙は共有契約を満たすこと。
func TestKeyScopesContract(t *testing.T) {
	contract.RunKeyScopes(t, memoryFixture)
}

//spec:covers REQ-SIGNINGKEYS-015: メモリの OIDC の鍵が用途と方式、ローテーションと公開の共有契約を満たすこと。
func TestOIDCSigningKeyContract(t *testing.T) {
	contract.RunRS256Usages(t, memoryFixture)
}

//spec:covers REQ-SIGNINGKEYS-010: 無効化しても鍵素材を保持し、公開から外し、有効な鍵と境界を保つ。
func TestDisableKeyContract(t *testing.T) {
	contract.RunDisable(t, memoryFixture)
}

func memoryFixture(t *testing.T) contract.Fixture {
	t.Helper()
	store, err := keys_memory.NewInMemoryKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	return contract.Fixture{Store: store, Context: tenantCtx("tenant-a")}
}

//spec:covers REQ-SIGNINGKEYS-016: メモリの提供元は読み取りで鍵を作らず、作成の操作だけが鍵の集合を始めること。
func TestProvisionContract(t *testing.T) {
	contract.RunProvision(t, memoryFixture)
}
