// Package testing_connections は、テストの準備として下流への接続を任意の状態に置く。
package testing_connections

import (
	"context"
	"errors"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
)

// Put は、登録済みの接続の全体を conn に置き換える。資格情報の秘密の値は変えない。
func Put(ctx context.Context, connections provisioningports.ProvisioningConnectionRepository, conn *provisioningdomain.ProvisioningConnection) error {
	stored, err := connections.Update(ctx, conn.TenantID, conn.ApplicationID, func(current *provisioningdomain.ProvisioningConnection) (*string, error) {
		*current = *conn
		return nil, nil //nolint:nilnil // 資格情報を変えないことを表す。
	})
	if err == nil && stored == nil {
		return errors.New("the connection is not registered")
	}
	return err
}
