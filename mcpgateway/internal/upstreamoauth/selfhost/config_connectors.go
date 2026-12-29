package selfhost

import (
	"context"
	"errors"
	"slices"
	"strings"

	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
)

// configConnectors は、配布した設定ファイルのコネクタを読み取り専用で返す。コネクタを変えるには
// 設定を変えて起動し直すので、書き込みは受け付けない。
type configConnectors []upstreamoauthdomain.Connector

var errConfiguredConnectors = errors.New("upstream OAuth connectors come from the configuration file")

// add は起動時に一件を加える。同じテナントの同じ名前は受け付けない。
func (c *configConnectors) add(connector upstreamoauthdomain.Connector) error {
	if slices.ContainsFunc(*c, func(existing upstreamoauthdomain.Connector) bool {
		return existing.TenantID == connector.TenantID && existing.Name == connector.Name && existing.ID != connector.ID
	}) {
		return errors.New("duplicate upstream OAuth connector name")
	}
	*c = append(slices.DeleteFunc(*c, func(existing upstreamoauthdomain.Connector) bool { return existing.ID == connector.ID }), connector)
	slices.SortFunc(*c, func(a, b upstreamoauthdomain.Connector) int { return strings.Compare(a.Name, b.Name) })
	return nil
}

func (c configConnectors) Find(_ context.Context, tenantID, id string) (*upstreamoauthdomain.Connector, error) {
	for _, existing := range c {
		if existing.ID == id && existing.TenantID == tenantID {
			existing.AllowedScopes = slices.Clone(existing.AllowedScopes)
			return &existing, nil
		}
	}
	return nil, nil //nolint:nilnil // 見つからないことは、保存先の実装と同じく nil で表す。
}

func (c configConnectors) List(_ context.Context, tenantID string) ([]*upstreamoauthdomain.Connector, error) {
	result := []*upstreamoauthdomain.Connector{}
	for _, existing := range c {
		if existing.TenantID == tenantID {
			existing.AllowedScopes = slices.Clone(existing.AllowedScopes)
			result = append(result, &existing)
		}
	}
	return result, nil
}

func (configConnectors) Create(context.Context, *upstreamoauthdomain.Connector) error {
	return errConfiguredConnectors
}

func (configConnectors) Update(context.Context, *upstreamoauthdomain.Connector) error {
	return errConfiguredConnectors
}

func (configConnectors) Delete(context.Context, string, string) (bool, error) {
	return false, errConfiguredConnectors
}
