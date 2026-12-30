// Package ports defines the boundaries required by OAuth2 consent use cases.
package ports

import (
	"context"
	"errors"
	"time"

	consentdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/consent/domain"
)

// ErrConsentHeld は、撤回していない同意か付与がすでにあり、Grant が書かなかったことを表す。
var ErrConsentHeld = errors.New("an unrevoked consent already exists")

// ErrConsentNotHeld は、撤回していない同意か付与がなく、Renew が書かなかったことを表す。
var ErrConsentNotHeld = errors.New("no unrevoked consent exists")

type ConsentRepository interface {
	Find(ctx context.Context, tenantID, sub, clientID string) (*consentdomain.Consent, error)
	FindAll(ctx context.Context, tenantID string) ([]*consentdomain.Consent, error)
	// ListPage returns up to limit consents for tenantID ordered by
	// (user_id, client_id) ascending, strictly after the keyset (afterUserID,
	// afterClientID). Pass "", "" for the first page. Backs ListAdminConsents
	// keyset pagination.
	ListPage(ctx context.Context, tenantID, afterUserID, afterClientID string, limit int) ([]*consentdomain.Consent, error)
	ListPageBefore(ctx context.Context, tenantID, beforeUserID, beforeClientID string, limit int) ([]*consentdomain.Consent, error)
	// Grant は、同意がないか撤回済みのときだけ、c を記録する。撤回していない同意があれば書かずに ErrConsentHeld を返す。
	// 書けた付与は、新しく consents の使用量を一つ占める。
	Grant(ctx context.Context, tenantID string, c *consentdomain.Consent) error
	// Renew は、撤回していない同意のスコープと期間を c で置き換える。なければ書かずに ErrConsentNotHeld を返す。
	Renew(ctx context.Context, tenantID string, c *consentdomain.Consent) error
	// Revoke は未撤回の同意を now に撤回したものとして記録する。撤回済みか、なければ何もせず false を返す。
	Revoke(ctx context.Context, tenantID, sub, clientID string, now time.Time) (bool, error)
	// DeleteAllForSub は anonymize cascade から呼ばれる。
	// 対象 sub の Consent と Agent への代行を物理削除し、消した行のうち撤回していない行の件数を返す。
	// 撤回していない行（期限切れを含む）は consents の使用量を占めており、呼び出し側が減算に使う。
	DeleteAllForSub(ctx context.Context, sub string) (int, error)

	// 以降は Agent への代行の付与の操作である。付与は同意と同じ保管先の別の行で、上の
	// クライアントの同意の操作には現れない。
	FindAgentDelegation(ctx context.Context, tenantID, sub, agentID string) (*consentdomain.Consent, error)
	// ListAgentDelegations は sub のすべての状態の付与を agent_id の昇順に返す。
	ListAgentDelegations(ctx context.Context, tenantID, sub string) ([]*consentdomain.Consent, error)
	// ListDelegationsForAgent は対象 Agent の全状態の付与を、同じテナント内で読む。
	ListDelegationsForAgent(ctx context.Context, tenantID, agentID string) ([]*consentdomain.Consent, error)
	// ListAgentDelegationPage は tenantID の付与を (user_id, agent_id) の昇順に、キーセットの
	// 後から limit 件まで返す。最初のページには "", "" を渡す。
	ListAgentDelegationPage(ctx context.Context, tenantID, afterUserID, afterAgentID string, limit int) ([]*consentdomain.Consent, error)
	ListAgentDelegationPageBefore(ctx context.Context, tenantID, beforeUserID, beforeAgentID string, limit int) ([]*consentdomain.Consent, error)
	// GrantAgentDelegation と RenewAgentDelegation は、同意の Grant と Renew と同じ条件で付与を書く。last_used_at は保つ。
	GrantAgentDelegation(ctx context.Context, tenantID string, c *consentdomain.Consent) error
	RenewAgentDelegation(ctx context.Context, tenantID string, c *consentdomain.Consent) error
	// RevokeAgentDelegation は未撤回の付与を now に撤回したものとして記録する。撤回済みか、なければ何もせず false を返す。
	RevokeAgentDelegation(ctx context.Context, tenantID, sub, agentID string, now time.Time) (bool, error)
	// TouchAgentDelegation は付与の last_used_at を at にする。
	TouchAgentDelegation(ctx context.Context, tenantID, sub, agentID string, at time.Time) error
}
