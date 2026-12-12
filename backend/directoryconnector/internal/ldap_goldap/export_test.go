package ldap_goldap

import (
	"context"

	directoryconnectorports "github.com/ambi/idmagic/backend/directoryconnector/internal/ports"
)

var CompleteRange = completeRange

// CompleteRangeOn は、接続した検索の手順で範囲の続きを読み足す。実物の DC が範囲の要求に応じることを試す。
func CompleteRangeOn(ctx context.Context, open directoryconnectorports.DirectorySession, dn, name string, values [][]byte) (string, [][]byte, error) {
	return open.(*session).completeRange(ctx, dn, name, values)
}
