package main

import (
	"bytes"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext"
)

// 生成した鍵セットは DATA_KEY_PROVIDER=static がそのまま読める形であり、設定も
// データベースも読まずに作れる (組み立てが呼ばれない)。
func TestGenerateDataMasterKeysetWritesAKeysetTheStaticProviderReads(t *testing.T) {
	var out bytes.Buffer
	in, assembled := countedLaunch(map[string]string{"PERSISTENCE": "postgres"})
	in.stdout = &out
	if err := run(t.Context(), []string{"generate-data-master-keyset"}, in); err != nil {
		t.Fatalf("generate-data-master-keyset: %v", err)
	}
	if *assembled != 0 {
		t.Fatalf("dependencies assembled %d times, want none", *assembled)
	}
	if _, err := envelope_cleartext.NewKeysetMasterKeyProvider(out.Bytes()); err != nil {
		t.Fatalf("the generated keyset must be readable by the static provider: %v", err)
	}
}
