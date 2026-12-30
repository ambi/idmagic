package db_postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
)

var _ wsfedports.WsFedRelyingPartyRepository = (*WsFedRelyingPartyRepository)(nil)

// WsFedRelyingPartyRepository は WS-Federation RP trust の PostgreSQL 実装。
// クエリは sqlc 生成で管理する。
type WsFedRelyingPartyRepository struct {
	Pool sharedpg.DB
}

func relyingPartyFromRow[R relyingPartyRow](r *R) (*wsfeddomain.WsFedRelyingParty, error) {
	row := GetWsFedRelyingPartyRow(*r)
	rp := &wsfeddomain.WsFedRelyingParty{
		TenantID: row.TenantID, Wtrealm: row.Wtrealm, DisplayName: row.DisplayName,
		ApplicationID: sharedpg.UUIDString(row.ApplicationID),
		Audience:      row.Audience, TokenType: wsfeddomain.WsFedTokenType(row.TokenType),
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if err := json.Unmarshal(row.ReplyUrls, &rp.ReplyURLs); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.ClaimPolicy, &rp.ClaimPolicy); err != nil {
		return nil, err
	}
	if len(row.UsernameTokenIdentifier) > 0 {
		if err := json.Unmarshal(row.UsernameTokenIdentifier, &rp.UsernameTokenIdentifier); err != nil {
			return nil, err
		}
	}
	if len(row.EntraProfile) > 0 && string(row.EntraProfile) != "null" {
		profile := &rp.EntraProfile
		if err := json.Unmarshal(row.EntraProfile, profile); err != nil {
			return nil, err
		}
	}
	return rp, rp.Validate()
}

func (r *WsFedRelyingPartyRepository) FindByWtrealm(ctx context.Context, tenantID, wtrealm string) (*wsfeddomain.WsFedRelyingParty, error) {
	row, err := New(r.Pool).GetWsFedRelyingParty(ctx, GetWsFedRelyingPartyParams{TenantID: tenantID, Wtrealm: wtrealm})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return relyingPartyFromRow(row)
}

func (r *WsFedRelyingPartyRepository) ListAll(ctx context.Context, tenantID string) ([]*wsfeddomain.WsFedRelyingParty, error) {
	rows, err := New(r.Pool).ListWsFedRelyingPartiesByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*wsfeddomain.WsFedRelyingParty, 0, len(rows))
	for _, row := range rows {
		rp, err := relyingPartyFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, rp)
	}
	return out, nil
}

func (r *WsFedRelyingPartyRepository) Create(ctx context.Context, rp *wsfeddomain.WsFedRelyingParty) error {
	columns, err := relyingPartyJSONOf(rp)
	if err != nil {
		return err
	}
	err = New(r.Pool).CreateWsFedRelyingParty(ctx, CreateWsFedRelyingPartyParams{
		TenantID: rp.TenantID, Wtrealm: rp.Wtrealm, DisplayName: rp.DisplayName, ReplyUrls: columns.replyURLs,
		Audience: rp.Audience, TokenType: string(rp.TokenType), ClaimPolicy: columns.claimPolicy,
		CreatedAt: rp.CreatedAt, UpdatedAt: rp.UpdatedAt,
		UsernameTokenIdentifier: columns.identifier,
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		return wsfedports.ErrRelyingPartyAlreadyRegistered
	}
	return err
}

// Update はトランザクションの中で行を FOR UPDATE で固定して読み直し、change の結果を当てる。
// 行がなければ固定するものがないので、change に nil を渡し、作成は Create に任せる。
func (r *WsFedRelyingPartyRepository) Update(ctx context.Context, tenantID, wtrealm string, change wsfedports.RelyingPartyChange) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var current *wsfeddomain.WsFedRelyingParty
	row, err := New(tx).GetWsFedRelyingPartyForUpdate(ctx, GetWsFedRelyingPartyForUpdateParams{TenantID: tenantID, Wtrealm: wtrealm})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return err
	default:
		if current, err = relyingPartyFromRow(row); err != nil {
			return err
		}
	}
	outcome, err := change(current)
	if err != nil {
		return err
	}
	switch {
	case outcome == wsfedports.RelyingPartySaved && current != nil:
		err = updateRelyingParty(ctx, tx, current)
	case outcome == wsfedports.RelyingPartyDeleted:
		err = New(tx).DeleteWsFedRelyingParty(ctx, DeleteWsFedRelyingPartyParams{TenantID: tenantID, Wtrealm: wtrealm})
	default:
		return nil
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// relyingPartyJSON は、JSONB の列に書く値である。
type relyingPartyJSON struct{ replyURLs, claimPolicy, identifier []byte }

// relyingPartyJSONOf は、保存できる通常の RP の JSONB の値を返す。Entra の連携は UpdateEntra だけが保存する。
func relyingPartyJSONOf(rp *wsfeddomain.WsFedRelyingParty) (out relyingPartyJSON, err error) {
	if err := rp.Validate(); err != nil {
		return out, err
	}
	if rp.EntraProfile != nil {
		return out, errors.New("entra federation: save the Entra profile through UpdateEntra")
	}
	if out.replyURLs, err = json.Marshal(rp.ReplyURLs); err != nil {
		return out, err
	}
	if out.claimPolicy, err = json.Marshal(rp.ClaimPolicy); err != nil {
		return out, err
	}
	out.identifier, err = json.Marshal(rp.UsernameTokenIdentifier)
	return out, err
}

func updateRelyingParty(ctx context.Context, db DBTX, rp *wsfeddomain.WsFedRelyingParty) error {
	columns, err := relyingPartyJSONOf(rp)
	if err != nil {
		return err
	}
	return New(db).UpdateWsFedRelyingParty(ctx, UpdateWsFedRelyingPartyParams{
		TenantID: rp.TenantID, Wtrealm: rp.Wtrealm, DisplayName: rp.DisplayName, ReplyUrls: columns.replyURLs,
		Audience: rp.Audience, TokenType: string(rp.TokenType), ClaimPolicy: columns.claimPolicy,
		UpdatedAt: rp.UpdatedAt, UsernameTokenIdentifier: columns.identifier,
	})
}

func (r *WsFedRelyingPartyRepository) Delete(ctx context.Context, tenantID, wtrealm string) error {
	return New(r.Pool).DeleteWsFedRelyingParty(ctx, DeleteWsFedRelyingPartyParams{TenantID: tenantID, Wtrealm: wtrealm})
}

// FindEntra は、Microsoft 365 の Application の Entra の連携を返す。
func (r *WsFedRelyingPartyRepository) FindEntra(ctx context.Context, tenantID, applicationID string) (*wsfeddomain.WsFedRelyingParty, error) {
	appID, ok := parseUUID(applicationID)
	if !ok {
		return nil, nil
	}
	row, err := New(r.Pool).GetEntraRelyingParty(ctx, GetEntraRelyingPartyParams{TenantID: tenantID, ApplicationID: appID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return relyingPartyFromRow(row)
}

// UpdateEntra は、テナントの Entra の連携をアプリの ID の順に固定して読み直す。順序を揃えるのは、
// 二つのアプリへの並行する構成が互いを待たないためである。
func (r *WsFedRelyingPartyRepository) UpdateEntra(ctx context.Context, tenantID, applicationID string, change wsfedports.EntraChange) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := New(tx).LockEntraRelyingParties(ctx, tenantID)
	if err != nil {
		return err
	}
	var current *wsfeddomain.WsFedRelyingParty
	others := make([]*wsfeddomain.WsFedRelyingParty, 0, len(rows))
	for _, row := range rows {
		rp, err := relyingPartyFromRow(row)
		if err != nil {
			return err
		}
		if rp.ApplicationID == applicationID {
			current = rp
			continue
		}
		others = append(others, rp)
	}
	outcome, err := change(current, others)
	if err != nil || outcome != wsfedports.RelyingPartySaved || current == nil {
		return err
	}
	params, err := entraRowParams(current)
	if err != nil {
		return err
	}
	if err := New(tx).UpdateEntraRelyingParty(ctx, UpdateEntraRelyingPartyParams{
		TenantID: params.TenantID, ApplicationID: params.ApplicationID, DisplayName: params.DisplayName,
		ReplyUrls: params.ReplyUrls, Audience: params.Audience, TokenType: params.TokenType,
		ClaimPolicy: params.ClaimPolicy, EntraProfile: params.EntraProfile, UpdatedAt: params.UpdatedAt,
		UsernameTokenIdentifier: params.UsernameTokenIdentifier,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// InsertEntraRelyingParty は、呼び出し側の確定の中で Microsoft 365 の Application の Entra の連携を作る。
// 同じテナントに同じ Entra のテナント ID の連携があれば ErrEntraTenantInUse を返す。
func InsertEntraRelyingParty(ctx context.Context, tx pgx.Tx, rp *wsfeddomain.WsFedRelyingParty) error {
	params, err := entraRowParams(rp)
	if err != nil {
		return err
	}
	err = New(tx).InsertEntraRelyingParty(ctx, params)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "wsfed_relying_parties_entra_tenant_key" {
		return wsfeddomain.ErrEntraTenantInUse
	}
	return err
}

func entraRowParams(rp *wsfeddomain.WsFedRelyingParty) (InsertEntraRelyingPartyParams, error) {
	if err := rp.Validate(); err != nil {
		return InsertEntraRelyingPartyParams{}, err
	}
	if rp.EntraProfile == nil {
		return InsertEntraRelyingPartyParams{}, errors.New("entra federation: the relying party has no Entra profile")
	}
	appID, ok := parseUUID(rp.ApplicationID)
	if !ok {
		return InsertEntraRelyingPartyParams{}, errors.New("entra federation: the application ID is not a UUID")
	}
	replyURLs, err := json.Marshal(rp.ReplyURLs)
	if err != nil {
		return InsertEntraRelyingPartyParams{}, err
	}
	claimPolicy, err := json.Marshal(rp.ClaimPolicy)
	if err != nil {
		return InsertEntraRelyingPartyParams{}, err
	}
	profile, err := json.Marshal(rp.EntraProfile)
	if err != nil {
		return InsertEntraRelyingPartyParams{}, err
	}
	identifier, err := json.Marshal(rp.UsernameTokenIdentifier)
	if err != nil {
		return InsertEntraRelyingPartyParams{}, err
	}
	return InsertEntraRelyingPartyParams{
		TenantID: rp.TenantID, Wtrealm: rp.Wtrealm, ApplicationID: appID, DisplayName: rp.DisplayName,
		ReplyUrls: replyURLs, Audience: rp.Audience, TokenType: string(rp.TokenType), ClaimPolicy: claimPolicy,
		EntraProfile: profile, CreatedAt: rp.CreatedAt, UpdatedAt: rp.UpdatedAt,
		UsernameTokenIdentifier: identifier,
	}, nil
}

func parseUUID(value string) (pgtype.UUID, bool) {
	var out pgtype.UUID
	if !sharedpg.IsUUIDText(value) || out.Scan(value) != nil {
		return pgtype.UUID{}, false
	}
	return out, true
}

// relyingPartyRow は、列が同じ RP の読み取りのクエリごとに sqlc が生成する行の型である。
type relyingPartyRow interface {
	GetWsFedRelyingPartyRow | GetWsFedRelyingPartyForUpdateRow | GetEntraRelyingPartyRow | LockEntraRelyingPartyRow |
		ListWsFedRelyingPartiesByTenantRow | LockEntraRelyingPartiesRow
}

// DeleteEntra は、Microsoft 365 の Application の Entra の連携を消す (冪等)。Application の削除が外部キーで
// 連鎖して消した後に呼ばれても何もしない。ドメインが残れば消さずに ErrEntraFederationDomainsRemain を返す。
func (r *WsFedRelyingPartyRepository) DeleteEntra(ctx context.Context, tenantID, applicationID string) error {
	appID, ok := parseUUID(applicationID)
	if !ok {
		return nil
	}
	_, err := sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		if err := LockEntraForDeletion(ctx, tx, tenantID, applicationID); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, New(tx).DeleteEntraRelyingParty(ctx, DeleteEntraRelyingPartyParams{TenantID: tenantID, ApplicationID: appID})
	})
	return err
}

// LockEntraForDeletion は、呼び出し側の確定の中でアプリの Entra の連携を固定し、ドメインが残れば
// ErrEntraFederationDomainsRemain を返す。連携がなければ何もしない。固定は確定まで続くので、判定の後に
// ドメインの構成が確定することはない。
func LockEntraForDeletion(ctx context.Context, tx pgx.Tx, tenantID, applicationID string) error {
	appID, ok := parseUUID(applicationID)
	if !ok {
		return nil
	}
	row, err := New(tx).LockEntraRelyingParty(ctx, LockEntraRelyingPartyParams{TenantID: tenantID, ApplicationID: appID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	rp, err := relyingPartyFromRow(row)
	if err != nil {
		return err
	}
	if rp.EntraProfile != nil && len(rp.EntraProfile.Domains) > 0 {
		return wsfeddomain.ErrEntraFederationDomainsRemain
	}
	return nil
}
