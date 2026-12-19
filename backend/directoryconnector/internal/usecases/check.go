package usecases

import (
	"context"
	"fmt"

	directoryconnectordomain "github.com/ambi/idmagic/backend/directoryconnector/internal/domain"
	directoryconnectorports "github.com/ambi/idmagic/backend/directoryconnector/internal/ports"
)

// CheckResult は、完全な再同期で送るはずの User と Group の項目の数と、送らないエントリである。
// Groups は、メンバーの多さで複数の項目に分ける前のグループの数である。
type CheckResult struct {
	Items   int
	Groups  int
	Skipped []directoryconnectordomain.IncompleteEntryError
}

// Check は同期と同じ接続、検索、対応付けで検索の範囲の全件を読み、IdMagic へは何も送らない
// (REQ-DIRECTORYCONNECTOR-006)。差分の位置も読み書きしない。
func Check(ctx context.Context, directory directoryconnectorports.Directory, dialect directoryconnectordomain.Dialect, scope directoryconnectordomain.Scope, mapping, groupMapping directoryconnectordomain.AttributeMapping) (CheckResult, error) {
	session, err := directory.Connect(ctx)
	if err != nil {
		return CheckResult{}, fmt.Errorf("connect to ldap: %w", err)
	}
	defer func() { _ = session.Close() }()
	var result CheckResult
	skip := func(incomplete *directoryconnectordomain.IncompleteEntryError) {
		result.Skipped = append(result.Skipped, *incomplete)
	}
	err = readItems(ctx, session, dialect, scope.BaseDNs, scope.Filter, mapping,
		func(directoryconnectordomain.Item) error {
			result.Items++
			return nil
		}, skip)
	if err == nil && scope.GroupFilter != "" {
		err = readGroups(ctx, session, dialect, scope, scope.GroupFilter, groupMapping, func(directoryconnectordomain.GroupItem) error {
			result.Groups++
			return nil
		}, skip)
	}
	if err != nil {
		return result, fmt.Errorf("search: %w", err)
	}
	return result, nil
}
