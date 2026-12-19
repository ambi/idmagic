package db_memory

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/ambi/idmagic/backend/shared/kernel"
	sharedmem "github.com/ambi/idmagic/backend/shared/storage/db_memory"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// =====================================================================
// AuthorizationRequestStore (OAuth2)
// =====================================================================

type AuthorizationRequestStore struct {
	mu       sync.RWMutex
	requests map[string]*oauthdomain.AuthorizationRequest
}

func NewAuthorizationRequestStore() *AuthorizationRequestStore {
	return &AuthorizationRequestStore{requests: map[string]*oauthdomain.AuthorizationRequest{}}
}

func (s *AuthorizationRequestStore) Save(_ context.Context, req *oauthdomain.AuthorizationRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sharedmem.DefaultScope(&req.TenantID, kernel.DefaultTenantID)
	s.requests[req.ID] = req
	return nil
}

func (s *AuthorizationRequestStore) Find(_ context.Context, id string) (*oauthdomain.AuthorizationRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.requests[id], nil
}

func (s *AuthorizationRequestStore) UpdateState(_ context.Context, id string, state spec.AuthorizationCodeFlowState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, ok := s.requests[id]
	if !ok {
		return fmt.Errorf("authorization request %q not found", id)
	}
	next, err := spec.TransitionAuthorizationCodeFlow(req.State, eventForTargetState(req.State, state))
	if err != nil {
		return fmt.Errorf("invalid transition %q → %q: %w", req.State, state, err)
	}
	req.State = next
	return nil
}

func (s *AuthorizationRequestStore) AttachAuthentication(
	_ context.Context,
	id, sub string,
	authTime int64,
	amr []string,
	acr, sid string,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, ok := s.requests[id]
	if !ok {
		return fmt.Errorf("authorization request %q not found", id)
	}
	req.UserID = &sub
	req.AuthTime = &authTime
	req.AMR = slices.Clone(amr)
	req.ACR = &acr
	if sid != "" {
		req.Sid = &sid
	}
	return nil
}

func (s *AuthorizationRequestStore) ReplaceScope(_ context.Context, id, scope string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, ok := s.requests[id]
	if !ok {
		return fmt.Errorf("authorization request %q not found", id)
	}
	req.Scope = scope
	return nil
}

func (s *AuthorizationRequestStore) SetPendingResponse(_ context.Context, id string, parameters map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, ok := s.requests[id]
	if !ok {
		return fmt.Errorf("authorization request %q not found", id)
	}
	req.PendingResponse = maps.Clone(parameters)
	return nil
}

func (s *AuthorizationRequestStore) TakePendingResponse(_ context.Context, id string) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, ok := s.requests[id]
	if !ok {
		return nil, nil
	}
	parameters := req.PendingResponse
	req.PendingResponse = nil
	return parameters, nil
}

func eventForTargetState(_, to spec.AuthorizationCodeFlowState) spec.AuthorizationCodeFlowEvent {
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
