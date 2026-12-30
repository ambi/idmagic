package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5"
)

// AuthorizationRequestStore は /authorize の中間状態を PostgreSQL に保持する。
// state を含む full record を payload JSONB に持ち、状態遷移 (UpdateState /
// AttachAuthentication) は tx + SELECT FOR UPDATE の read-modify-write で直列化する。
// tenant は ctx から解決し fail-closed 述語に含める。
type AuthorizationRequestStore struct{ Pool sharedpg.DB }

var errAuthorizationRequestNotFound = errors.New("authorization request not found")

func (s *AuthorizationRequestStore) Create(ctx context.Context, req *oauthdomain.AuthorizationRequest) error {
	req.TenantID = tenantports.TenantID(ctx)
	if err := req.Validate(); err != nil {
		return err
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	return New(s.Pool).CreateAuthorizationRequest(ctx, CreateAuthorizationRequestParams{
		ID:        req.ID,
		TenantID:  req.TenantID,
		ExpiresAt: req.ExpiresAt,
		Payload:   payload,
	})
}

func (s *AuthorizationRequestStore) Find(ctx context.Context, id string) (*oauthdomain.AuthorizationRequest, error) {
	payload, err := New(s.Pool).FindAuthorizationRequest(ctx, FindAuthorizationRequestParams{
		ID:       id,
		TenantID: tenantports.TenantID(ctx),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var req oauthdomain.AuthorizationRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	return &req, req.Validate()
}

// mutate は tx 内で行をロックし、payload を読み出して change を適用し書き戻す。
func (s *AuthorizationRequestStore) mutate(ctx context.Context, id string, change func(*oauthdomain.AuthorizationRequest) error) error {
	tenantID := tenantports.TenantID(ctx)
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)
	payload, err := q.LockAuthorizationRequest(ctx, LockAuthorizationRequestParams{ID: id, TenantID: tenantID})
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: %q", errAuthorizationRequestNotFound, id)
	}
	if err != nil {
		return err
	}
	var req oauthdomain.AuthorizationRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		return err
	}
	if err := change(&req); err != nil {
		return err
	}
	if err := req.Validate(); err != nil {
		return err
	}
	next, err := json.Marshal(&req)
	if err != nil {
		return err
	}
	if err := q.UpdateAuthorizationRequestPayload(ctx, UpdateAuthorizationRequestPayloadParams{
		Payload:  next,
		ID:       id,
		TenantID: tenantID,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *AuthorizationRequestStore) UpdateState(ctx context.Context, id string, state spec.AuthorizationCodeFlowState) error {
	return s.mutate(ctx, id, func(req *oauthdomain.AuthorizationRequest) error {
		next, err := spec.TransitionAuthorizationCodeFlow(req.State, eventForTargetState(state))
		if err != nil {
			return fmt.Errorf("invalid transition %q → %q: %w", req.State, state, err)
		}
		req.State = next
		return nil
	})
}

func (s *AuthorizationRequestStore) AttachAuthentication(ctx context.Context, id, sub string, authTime int64, amr []string, acr, sid string) error {
	return s.mutate(ctx, id, func(req *oauthdomain.AuthorizationRequest) error {
		req.UserID = &sub
		req.AuthTime = &authTime
		req.AMR = slices.Clone(amr)
		req.ACR = &acr
		if sid != "" {
			req.Sid = &sid
		}
		return nil
	})
}

func (s *AuthorizationRequestStore) ReplaceScope(ctx context.Context, id, scope string) error {
	return s.mutate(ctx, id, func(req *oauthdomain.AuthorizationRequest) error {
		req.Scope = scope
		return nil
	})
}

func (s *AuthorizationRequestStore) SetPendingResponse(ctx context.Context, id string, parameters map[string]string) error {
	return s.mutate(ctx, id, func(req *oauthdomain.AuthorizationRequest) error {
		req.PendingResponse = maps.Clone(parameters)
		return nil
	})
}

// TakePendingResponse は行ロックの下で応答を読み、消してから返す。並行の取り出しは同じ行の
// ロックで直列化され、後の側は消された後の空を読む。
func (s *AuthorizationRequestStore) TakePendingResponse(ctx context.Context, id string) (map[string]string, error) {
	var taken map[string]string
	err := s.mutate(ctx, id, func(req *oauthdomain.AuthorizationRequest) error {
		taken, req.PendingResponse = req.PendingResponse, nil
		return nil
	})
	if errors.Is(err, errAuthorizationRequestNotFound) {
		return nil, nil
	}
	return taken, err
}

func (s *AuthorizationRequestStore) DeleteExpiredBatch(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	deleted, err := New(s.Pool).DeleteExpiredAuthorizationRequestsBatch(ctx, DeleteExpiredAuthorizationRequestsBatchParams{
		Cutoff:     cutoff,
		BatchLimit: int32(limit), //nolint:gosec // G115: small housekeeping batch size
	})
	return int(deleted), err
}

// eventForTargetState は目標状態へ遷移させる event を返す。
func eventForTargetState(to spec.AuthorizationCodeFlowState) spec.AuthorizationCodeFlowEvent {
	switch to {
	case spec.AuthFlowAuthenticationPending:
		return spec.EventStartAuthentication
	case spec.AuthFlowAuthenticated:
		return spec.EventAuthenticateUser
	case spec.AuthFlowConsentPending:
		return spec.EventRequestConsent
	case spec.AuthFlowConsented:
		return spec.EventGrantConsent
	case spec.AuthFlowCodeIssued:
		return spec.EventIssueCode
	case spec.AuthFlowExchanged:
		return spec.EventRedeemCode
	case spec.AuthFlowRejected:
		return spec.EventRejectAuthorization
	case spec.AuthFlowExpired:
		return spec.EventExpireRequest
	}
	return spec.AuthorizationCodeFlowEvent("unknown")
}
