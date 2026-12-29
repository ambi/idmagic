package handlers_http

import (
	"context"
	"errors"
	"time"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	signinriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/usecases"
	userriskports "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

const listRiskySignInsQuery = "ListRiskySignIns"

type riskySignInResponse struct {
	ID                string     `json:"id"`
	UserID            string     `json:"user_id"`
	PreferredUsername string     `json:"preferred_username,omitempty"`
	DetectedAt        time.Time  `json:"detected_at"`
	RiskLevel         string     `json:"risk_level"`
	RiskSignals       []string   `json:"risk_signals"`
	IP                string     `json:"ip,omitempty"`
	CountryCode       string     `json:"country_code,omitempty"`
	UserAgent         string     `json:"user_agent,omitempty"`
	State             string     `json:"state"`
	ReviewedByUserID  string     `json:"reviewed_by_user_id,omitempty"`
	ReviewedAt        *time.Time `json:"reviewed_at,omitempty"`
}

func toRiskySignInResponse(signIn signinriskports.RiskySignIn, username string) riskySignInResponse {
	signals := signIn.RiskSignals
	if signals == nil {
		signals = []string{}
	}
	return riskySignInResponse{
		ID: signIn.ID, UserID: signIn.UserID, PreferredUsername: username, DetectedAt: signIn.DetectedAt,
		RiskLevel: signIn.RiskLevel, RiskSignals: signals, IP: signIn.IP, CountryCode: signIn.CountryCode, UserAgent: signIn.UserAgent,
		State: string(signIn.State), ReviewedByUserID: signIn.ReviewedByUserID, ReviewedAt: signIn.ReviewedAt,
	}
}

// riskySignInUsername は現在のユーザー名を返す。User が削除されていれば空を返す。
func riskySignInUsername(ctx context.Context, d httpdeps.Deps, userID string) (string, error) {
	user, err := d.UserRepo.FindBySub(ctx, userID)
	if err != nil || user == nil {
		return "", err
	}
	return user.PreferredUsername, nil
}

// toRiskySignInResponses は記録を応答の形にする。同じ User のユーザー名は一度だけ引く。
func toRiskySignInResponses(ctx context.Context, d httpdeps.Deps, signIns []signinriskports.RiskySignIn) ([]riskySignInResponse, error) {
	usernames := map[string]string{}
	responses := make([]riskySignInResponse, len(signIns))
	for i, signIn := range signIns {
		username, known := usernames[signIn.UserID]
		if !known {
			var err error
			if username, err = riskySignInUsername(ctx, d, signIn.UserID); err != nil {
				return nil, err
			}
			usernames[signIn.UserID] = username
		}
		responses[i] = toRiskySignInResponse(signIn, username)
	}
	return responses, nil
}

func parseReviewState(value string) (signinriskports.ReviewState, bool) {
	switch state := signinriskports.ReviewState(value); state {
	case "", signinriskports.Unreviewed, signinriskports.ConfirmedSafe, signinriskports.ConfirmedCompromised:
		return state, true
	default:
		return "", false
	}
}

// riskySignInBoundary はカーソルの基準点を返す。一覧の端から読む要求では nil を返す。
func riskySignInBoundary(page support.PageRequest) (boundary *signinriskports.RiskySignInPosition, ok bool) {
	if page.AfterPrimary == "" {
		return nil, true
	}
	at, err := time.Parse(time.RFC3339Nano, page.AfterPrimary)
	if err != nil {
		return nil, false
	}
	return &signinriskports.RiskySignInPosition{DetectedAt: at, ID: page.AfterID}, true
}

// HandleListRiskySignIns はリスクのあるサインインを新しい順に一覧する (REQ-AUTHENTICATION-048)。
func HandleListRiskySignIns(d httpdeps.Deps, c *echo.Context) error {
	r := contract.ListRiskySignIns{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	state, ok := parseReviewState(c.QueryParam("state"))
	if !ok {
		return r.Status400(c, contract.Problem("invalid_request", "The state is not a known review state."))
	}
	tenantID := support.RequestTenantID(c)
	queryHash := listRiskySignInsQuery + ":" + string(state)
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, queryHash, support.DefaultPageLimit, support.MaxPageLimit)
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request", err.Error()))
	}
	boundary, ok := riskySignInBoundary(page)
	if !ok {
		return r.Status400(c, contract.Problem("invalid_request", "The cursor is invalid. Start again from the first page."))
	}
	ctx := c.Request().Context()
	filter := signinriskports.RiskySignInFilter{TenantID: tenantID, State: state}
	list := d.SignInRiskRepo.ListPage
	if page.Direction == support.PageBackward {
		list = d.SignInRiskRepo.ListPageBefore
	}
	rows, err := list(ctx, filter, boundary, page.Limit+1)
	if err != nil {
		return err
	}
	totalItems, err := d.SignInRiskRepo.Count(ctx, filter)
	if err != nil {
		return err
	}
	rows, hasPrevious, hasNext := support.TrimPage(rows, page)
	if page.Anchor == support.PageAnchorEnd {
		rows = support.TrimEndPage(rows, totalItems, page.Limit)
	}
	responses, err := toRiskySignInResponses(ctx, d, rows)
	if err != nil {
		return err
	}
	metadata := support.CalculatePaginationMetadata(totalItems, page)
	support.SetPaginationHeaders(c, metadata)
	var firstPrimary, firstID, lastPrimary, lastID string
	if len(rows) > 0 {
		first, last := rows[0], rows[len(rows)-1]
		firstPrimary, firstID = first.DetectedAt.UTC().Format(time.RFC3339Nano), first.ID
		lastPrimary, lastID = last.DetectedAt.UTC().Format(time.RFC3339Nano), last.ID
	}
	if err := support.SetPaginationLinks(c, d.PaginationCodec, d.Issuer, tenantID, queryHash, page,
		firstPrimary, firstID, lastPrimary, lastID, hasPrevious, hasNext, metadata.TotalPages); err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"risky_sign_ins": responses}))
}

type riskySignInReviewResponses interface {
	Status200(c *echo.Context, body contract.Body) error
	Status404(c *echo.Context, body contract.Body) error
}

// reviewRiskySignIn は二つの確認に共通の、要求の検証と応答である。
func reviewRiskySignIn(
	d httpdeps.Deps, c *echo.Context, r riskySignInReviewResponses,
	confirm func(ctx context.Context, tenantID, id, actorUserID string, now time.Time) (signinriskports.RiskySignIn, error),
) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	ctx := c.Request().Context()
	signIn, err := confirm(ctx, support.RequestTenantID(c), c.Param("id"), actor.ID, clock.Now())
	if errors.Is(err, signinriskusecases.ErrRiskySignInNotFound) {
		return r.Status404(c, contract.Problem("risky_sign_in_not_found", "The risky sign-in does not exist."))
	}
	if err != nil {
		return err
	}
	username, err := riskySignInUsername(ctx, d, signIn.UserID)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toRiskySignInResponse(signIn, username)))
}

// HandleConfirmRiskySignInSafe はリスクのあるサインインの安全を確認する (REQ-AUTHENTICATION-049)。
func HandleConfirmRiskySignInSafe(d httpdeps.Deps, c *echo.Context) error {
	return reviewRiskySignIn(d, c, contract.ConfirmRiskySignInSafe{}, d.SignInRiskDeps().ConfirmSafe)
}

// HandleConfirmRiskySignInCompromised はリスクのあるサインインの侵害を確認する (REQ-AUTHENTICATION-050)。
func HandleConfirmRiskySignInCompromised(d httpdeps.Deps, c *echo.Context) error {
	return reviewRiskySignIn(d, c, contract.ConfirmRiskySignInCompromised{},
		func(ctx context.Context, tenantID, id, actorUserID string, now time.Time) (signinriskports.RiskySignIn, error) {
			return d.SignInRiskDeps().ConfirmCompromised(ctx, tenantID, id, actorUserID, now,
				func(ctx context.Context, signIn signinriskports.RiskySignIn) error {
					if err := sessionusecases.AdminEndUserAccess(ctx, accountSessionDeps(d), d.SessionTokens.RevokeTokensBySid,
						actorUserID, signIn.UserID, signIn.SessionID, now); err != nil {
						return err
					}
					return d.UserRiskDeps().RaiseToHigh(ctx, tenantID, signIn.UserID, userriskports.AdminConfirmedCompromised, now)
				})
		})
}
