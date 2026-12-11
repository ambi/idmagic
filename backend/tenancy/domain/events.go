package domain

import "time"

type TenantCreated struct {
	At          time.Time `json:"-"`
	ActorUserID string    `json:"actorUserId"`
	TenantID    string    `json:"tenantId"`
}

func (e *TenantCreated) EventType() string     { return "TenantCreated" }
func (e *TenantCreated) OccurredAt() time.Time { return e.At }

type TenantUpdated struct {
	At            time.Time `json:"-"`
	ActorUserID   string    `json:"actorUserId"`
	TenantID      string    `json:"tenantId"`
	ChangedFields []string  `json:"changedFields"`
}

func (e *TenantUpdated) EventType() string     { return "TenantUpdated" }
func (e *TenantUpdated) OccurredAt() time.Time { return e.At }

type TenantUserAttributeSchemaUpdated struct {
	At            time.Time `json:"-"`
	ActorUserID   string    `json:"actorUserId"`
	TenantID      string    `json:"tenantId"`
	AttributeKeys []string  `json:"attributeKeys"`
}

func (e *TenantUserAttributeSchemaUpdated) EventType() string {
	return "TenantUserAttributeSchemaUpdated"
}
func (e *TenantUserAttributeSchemaUpdated) OccurredAt() time.Time { return e.At }

type TenantGroupAttributeSchemaUpdated struct {
	At            time.Time `json:"-"`
	ActorUserID   string    `json:"actorUserId"`
	TenantID      string    `json:"tenantId"`
	AttributeKeys []string  `json:"attributeKeys"`
}

func (e *TenantGroupAttributeSchemaUpdated) EventType() string {
	return "TenantGroupAttributeSchemaUpdated"
}
func (e *TenantGroupAttributeSchemaUpdated) OccurredAt() time.Time { return e.At }

type TenantBrandingUpdated struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	ActorUserID   string    `json:"actorUserId"`
	ChangedFields []string  `json:"changedFields"`
}

func (e *TenantBrandingUpdated) EventType() string     { return "TenantBrandingUpdated" }
func (e *TenantBrandingUpdated) OccurredAt() time.Time { return e.At }

type TenantDisabled struct {
	At          time.Time `json:"-"`
	ActorUserID string    `json:"actorUserId"`
	TenantID    string    `json:"tenantId"`
}

func (e *TenantDisabled) EventType() string     { return "TenantDisabled" }
func (e *TenantDisabled) OccurredAt() time.Time { return e.At }

type TenantEnabled struct {
	At          time.Time `json:"-"`
	ActorUserID string    `json:"actorUserId"`
	TenantID    string    `json:"tenantId"`
}

func (e *TenantEnabled) EventType() string     { return "TenantEnabled" }
func (e *TenantEnabled) OccurredAt() time.Time { return e.At }

// TenantQuotaUpdated は上限の値を持たない。ChangedFields は要求に含まれたリソースの名前で、
// 更新が上書きの全体を置き換えるので、更新後に上書きを持つリソースの一覧と一致する。
type TenantQuotaUpdated struct {
	At            time.Time `json:"-"`
	ActorUserID   string    `json:"actorUserId"`
	TenantID      string    `json:"tenantId"`
	ChangedFields []string  `json:"changedFields"`
}

func (e *TenantQuotaUpdated) EventType() string     { return "TenantQuotaUpdated" }
func (e *TenantQuotaUpdated) OccurredAt() time.Time { return e.At }

// TenantEndpointStyleChanged は TenantUpdated と分ける。切替は発行者と RP ID を作り替え、
// 発行済みトークンと既存のパスキーを無効にするので、監査ログからこの操作だけを引けるようにする。
type TenantEndpointStyleChanged struct {
	At                    time.Time           `json:"-"`
	ActorUserID           string              `json:"actorUserId"`
	TenantID              string              `json:"tenantId"`
	PreviousEndpointStyle TenantEndpointStyle `json:"previousEndpointStyle"`
	EndpointStyle         TenantEndpointStyle `json:"endpointStyle"`
}

func (e *TenantEndpointStyleChanged) EventType() string     { return "TenantEndpointStyleChanged" }
func (e *TenantEndpointStyleChanged) OccurredAt() time.Time { return e.At }

type QuotaExceeded struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	Resource  string    `json:"resource"`
	HardLimit bool      `json:"hardLimit"`
}

func (e *QuotaExceeded) EventType() string     { return "QuotaExceeded" }
func (e *QuotaExceeded) OccurredAt() time.Time { return e.At }

// NotificationTemplateUpdated / NotificationTemplateReset は通知テンプレートの上書き
// 操作の監査イベント (wi-288)。文面そのものは記録せず、対象の key と locale
// だけを残す (本文には PII や復旧リンクが入りうるため)。
type NotificationTemplateUpdated struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ActorUserID string    `json:"actorUserId"`
	TemplateKey string    `json:"templateKey"`
	Locale      string    `json:"locale"`
}

func (e *NotificationTemplateUpdated) EventType() string     { return "NotificationTemplateUpdated" }
func (e *NotificationTemplateUpdated) OccurredAt() time.Time { return e.At }

type NotificationTemplateReset struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ActorUserID string    `json:"actorUserId"`
	TemplateKey string    `json:"templateKey"`
	Locale      string    `json:"locale"`
}

func (e *NotificationTemplateReset) EventType() string     { return "NotificationTemplateReset" }
func (e *NotificationTemplateReset) OccurredAt() time.Time { return e.At }

// EmailSent は、テナント管理者の試し送りのメールを送信境界へ渡した結果である。送信境界は
// フェイルオープンなので、送信の失敗は Delivered だけに現れる。Authentication と
// IdManagement も同じワイヤ表現（TypeSpec の EmailSent）で自分の送信を記録する。
type EmailSent struct {
	At        time.Time `json:"-"`
	ToHash    string    `json:"toHash"`
	Purpose   string    `json:"purpose"`
	Delivered bool      `json:"delivered"`
}

func (e *EmailSent) EventType() string     { return "EmailSent" }
func (e *EmailSent) OccurredAt() time.Time { return e.At }
