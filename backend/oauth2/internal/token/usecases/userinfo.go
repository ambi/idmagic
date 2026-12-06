// /userinfo (OIDC Core §5.3)
package usecases

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	tokendomain "github.com/ambi/idmagic/backend/oauth2/internal/token/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

type UserInfoInput struct {
	Scopes   []string
	Sub      string
	Active   bool
	ClientID string
	// ResolveAttributeDefs はユーザのテナントに有効な属性定義 (builtin + custom) を
	// 返す。nil の場合は属性ベースの claim 生成をスキップする。tenant_id は対象
	// ユーザを読み込んだ後に確定するため、関数として遅延解決する。
	ResolveAttributeDefs func(ctx context.Context, tenantID string) ([]userdomain.UserAttributeDef, error)
	// ClaimPolicy is the requesting OAuth2Client's per-application claim release
	// override (wi-73). nil means no override: only scope-gated standard
	// claims and ClaimsForScopes are issued.
	ClaimPolicy *claimdomain.ClaimMappingPolicy
}

// UserInfoResponse は sub と、ID トークンと同じ規則で選んだクレームである (REQ-OAUTH2-106)。
type UserInfoResponse struct {
	Sub    string
	Claims map[string]any
}

func (r UserInfoResponse) MarshalJSON() ([]byte, error) {
	body := make(map[string]any, len(r.Claims)+1)
	maps.Copy(body, r.Claims)
	body["sub"] = r.Sub
	return json.Marshal(body)
}

func UserInfo(
	ctx context.Context,
	repo userports.UserRepository,
	authorizer accessports.Authorizer,
	in UserInfoInput,
) (*UserInfoResponse, error) {
	req := spec.AuthZRequest{
		Subject:  spec.AuthZSubject{Type: "Client", ID: in.ClientID},
		Action:   spec.ActionUserInfoRead,
		Resource: spec.AuthZResource{Type: "UserInfo", Properties: spec.AuthZResourceProps{Scopes: in.Scopes, Revoked: !in.Active}},
	}
	d := spec.Evaluate(req)
	if authorizer != nil {
		var err error
		d, err = authorizer.Authorize(ctx, req)
		if err != nil {
			return nil, err
		}
	}
	if !d.Permit {
		if slices.Contains(d.Reasons, "token_has_openid_scope") {
			return nil, NewOAuthError("insufficient_scope", "openid scope is required")
		}
		return nil, NewOAuthError("invalid_request", "UserInfo was rejected: "+strings.Join(d.Reasons, ", "))
	}
	u, err := repo.FindBySubIncludingDeleted(ctx, in.Sub)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, NewOAuthError("invalid_request", "The user does not exist.")
	}
	if u.IsDeleted() {
		return nil, NewOAuthError("invalid_token", "user is unavailable")
	}
	if !u.IsActive() {
		return nil, NewOAuthError("invalid_token", "user is disabled")
	}
	var defs []userdomain.UserAttributeDef
	if in.ResolveAttributeDefs != nil {
		defs, err = in.ResolveAttributeDefs(ctx, u.TenantID)
		if err != nil {
			return nil, err
		}
	}
	sub, claims, err := tokendomain.ReleasedUserClaims(*u, defs, in.Scopes, in.ClaimPolicy)
	if err != nil {
		return nil, fmt.Errorf("issue UserInfo claims: %w", err)
	}
	return &UserInfoResponse{Sub: sub, Claims: claims}, nil
}
