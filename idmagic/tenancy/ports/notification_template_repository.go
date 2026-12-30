package ports

import (
	"context"

	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
)

// NotificationTemplateRepository は通知テンプレートのテナント上書きを保持する。
// 組込み既定カタログとレンダラは shared/notification が所有し、
// テナント単位の設定という関心だけを Tenancy が持つ。
//
// 行が存在しない (tenant_id, template_key, locale) は「組込み既定を使う」を意味し、
// 行の削除がそのまま「既定へのリセット」になる。バージョン管理は持たない。
type NotificationTemplateRepository interface {
	FindByKey(ctx context.Context, tenantID string, key notificationports.TemplateKey, locale string) (*notificationports.TemplateOverride, error)
	// ListAll は tenant の全上書きを返す。カタログの全 key × locale は呼び出し側が
	// 知っているため、ここでは存在する行だけを返す。
	ListAll(ctx context.Context, tenantID string) ([]*notificationports.TemplateOverride, error)
	// Update は、所有するテナントを固定して読み直した上書きに change を当てて書く。上書きがなければ change に
	// nil を渡し、change が nil を返せば上書きを消す。change は外部への作用を行わない。
	Update(ctx context.Context, tenantID string, key notificationports.TemplateKey, locale string, change func(*notificationports.TemplateOverride) (*notificationports.TemplateOverride, error)) (*notificationports.TemplateOverride, error)
	// Delete は上書きを削除し、削除した行があったかを返す。上書きが無い場合も成功する
	// (冪等)。
	Delete(ctx context.Context, tenantID string, key notificationports.TemplateKey, locale string) (bool, error)
}
