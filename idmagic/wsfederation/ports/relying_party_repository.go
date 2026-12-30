// Package ports は WsFederation モジュールの永続境界 (port) を定義する。
package ports

import (
	"context"

	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
)

// WsFedRelyingPartyRepository は WS-Federation relying party 登録の永続境界。
// 通常の RP は wtrealm で、Entra の連携は Microsoft 365 の Application の ID で識別する。
type WsFedRelyingPartyRepository interface {
	// FindByWtrealm は wtrealm に一致する通常の RP を返す。Entra の連携は返さない。存在しなければ (nil, nil)。
	FindByWtrealm(ctx context.Context, tenantID, wtrealm string) (*wsfeddomain.WsFedRelyingParty, error)
	// ListAll はテナント内の通常の RP と Entra の連携を wtrealm 昇順で返す。
	ListAll(ctx context.Context, tenantID string) ([]*wsfeddomain.WsFedRelyingParty, error)
	// Create は新しい通常の RP を保存する。同じ wtrealm の通常の RP があれば ErrRelyingPartyAlreadyRegistered を
	// 返し、その RP を変えない。Entra の連携は保存しない。
	Create(ctx context.Context, rp *wsfeddomain.WsFedRelyingParty) error
	// Delete は wtrealm に一致する通常の RP を削除する (冪等)。
	Delete(ctx context.Context, tenantID, wtrealm string) error
	// Update は、wtrealm に一致する通常の RP を、ほかの書き手を待たせて読み直し、change の結果を当てる。
	// RP がなければ change に nil を渡す。change がエラーを返せば何も変えずにそのエラーを返す。
	Update(ctx context.Context, tenantID, wtrealm string, change RelyingPartyChange) error
	// FindEntra は、Microsoft 365 の Application の Entra の連携を返す。存在しなければ (nil, nil)。
	FindEntra(ctx context.Context, tenantID, applicationID string) (*wsfeddomain.WsFedRelyingParty, error)
	// UpdateEntra は、テナントのすべての Entra の連携を、ほかの書き手を待たせて読み直し、対象のアプリの
	// 連携とほかのアプリの連携を change に渡す。対象がなければ change に nil を渡す。change が
	// RelyingPartySaved を返したときだけ、対象の連携を保存する。
	UpdateEntra(ctx context.Context, tenantID, applicationID string, change EntraChange) error
	// DeleteEntra は、Microsoft 365 の Application の Entra の連携を消す (冪等)。ドメインが残れば消さずに
	// wsfeddomain.ErrEntraFederationDomainsRemain を返す。
	DeleteEntra(ctx context.Context, tenantID, applicationID string) error
}

// EntraChange は、読み直した対象のアプリの Entra の連携への変更である。others はほかのアプリの連携である。
type EntraChange func(rp *wsfeddomain.WsFedRelyingParty, others []*wsfeddomain.WsFedRelyingParty) (RelyingPartyOutcome, error)

// RelyingPartyChange は、読み直した最新の RP への変更である。保存するなら rp を変えて RelyingPartySaved を返す。
type RelyingPartyChange func(rp *wsfeddomain.WsFedRelyingParty) (RelyingPartyOutcome, error)

// RelyingPartyOutcome は、Update が RP に当てる結果である。
type RelyingPartyOutcome int

const (
	// RelyingPartyUnchanged は RP を変えない。
	RelyingPartyUnchanged RelyingPartyOutcome = iota
	// RelyingPartySaved は、change が変えた RP を保存する。
	RelyingPartySaved
	// RelyingPartyDeleted は RP を削除する。
	RelyingPartyDeleted
)
