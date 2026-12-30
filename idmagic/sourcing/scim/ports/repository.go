package ports

import (
	"context"
	"errors"
)

var ErrSourceConflict = errors.New("SCIM source correspondence conflict")

type tokenIDKey struct{}

func WithTokenID(ctx context.Context, tokenID string) context.Context {
	return context.WithValue(ctx, tokenIDKey{}, tokenID)
}

func TokenID(ctx context.Context) string {
	id, _ := ctx.Value(tokenIDKey{}).(string)
	return id
}

type ScimUserRef struct {
	TenantID              string
	ScimID                string
	UserID                string
	SourceTokenID         string
	SourceAnchor          string
	DelegationConnectorID string
	DelegationExternalID  string
	DelegationRevision    int64
}

type ScimGroupRef struct {
	TenantID string
	ScimID   string
	GroupID  string
}

type ScimRepository interface {
	// CreateUserRef は新しい対応を保存する。同じ scim_id の対応があれば失敗し、別の User へ付け替えない。
	CreateUserRef(ctx context.Context, ref *ScimUserRef) error
	FindUserRefByScimID(ctx context.Context, tenantID, scimID string) (*ScimUserRef, error)
	FindUserRefByUserID(ctx context.Context, tenantID, userID string) (*ScimUserRef, error)
	FindUserRefByAnchor(ctx context.Context, tenantID, tokenID, anchor string) (*ScimUserRef, error)
	SetUserSourceAnchor(ctx context.Context, ref ScimUserRef) error
	SetUserDelegation(ctx context.Context, ref ScimUserRef) error
	FindUserRefsByUserIDs(ctx context.Context, tenantID string, userIDs []string) ([]*ScimUserRef, error)
	DeleteUserRef(ctx context.Context, tenantID, scimID string) error

	// CreateGroupRef は新しい対応を保存する。同じ scim_id の対応があれば失敗し、別の Group へ付け替えない。
	CreateGroupRef(ctx context.Context, ref *ScimGroupRef) error
	FindGroupRefByScimID(ctx context.Context, tenantID, scimID string) (*ScimGroupRef, error)
	FindGroupRefByGroupID(ctx context.Context, tenantID, groupID string) (*ScimGroupRef, error)
	FindGroupRefsByGroupIDs(ctx context.Context, tenantID string, groupIDs []string) ([]*ScimGroupRef, error)
	DeleteGroupRef(ctx context.Context, tenantID, scimID string) error
}
