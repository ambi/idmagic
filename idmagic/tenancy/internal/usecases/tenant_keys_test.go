package usecases

import (
	"context"
	"time"
)

// recordingKeys は署名鍵の集合の作成を記録する。err を設定すると作成に失敗する。
type recordingKeys struct {
	tenants []string
	err     error
}

func (k *recordingKeys) ProvisionTenantKeys(_ context.Context, tenantID string, _ time.Time) error {
	if k.err != nil {
		return k.err
	}
	k.tenants = append(k.tenants, tenantID)
	return nil
}
