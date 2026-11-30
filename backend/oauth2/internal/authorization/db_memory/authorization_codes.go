package db_memory

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/ambi/idmagic/backend/shared/kernel"
	sharedmem "github.com/ambi/idmagic/backend/shared/storage/db_memory"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// =====================================================================
// AuthorizationCodeStore (OAuth2)
// =====================================================================

type AuthorizationCodeStore struct {
	mu    sync.Mutex
	codes map[string]*oauthdomain.AuthorizationCodeRecord
}

func NewAuthorizationCodeStore() *AuthorizationCodeStore {
	return &AuthorizationCodeStore{codes: map[string]*oauthdomain.AuthorizationCodeRecord{}}
}

func (s *AuthorizationCodeStore) Save(_ context.Context, code *oauthdomain.AuthorizationCodeRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sharedmem.DefaultScope(&code.TenantID, kernel.DefaultTenantID)
	s.codes[code.Code] = cloneAuthorizationCode(code)
	return nil
}

func (s *AuthorizationCodeStore) Find(_ context.Context, code string) (*oauthdomain.AuthorizationCodeRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneAuthorizationCode(s.codes[code]), nil
}

func (s *AuthorizationCodeStore) Redeem(_ context.Context, code string, now time.Time) (*oauthdomain.AuthorizationCodeRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.codes[code]
	if !ok {
		return nil, nil
	}
	if rec.State != spec.AuthCodeRecordIssued {
		return nil, nil
	}
	next, err := spec.TransitionAuthorizationCodeRecord(rec.State, spec.RecordEventRedeem)
	if err != nil {
		return nil, err
	}
	rec.State = next
	t := now.UTC()
	rec.RedeemedAt = &t
	return cloneAuthorizationCode(rec), nil
}

func (s *AuthorizationCodeStore) MarkExpired(_ context.Context, code string) (*oauthdomain.AuthorizationCodeRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.codes[code]
	if !ok || rec.State != spec.AuthCodeRecordIssued {
		return nil, nil
	}
	next, err := spec.TransitionAuthorizationCodeRecord(rec.State, spec.RecordEventExpire)
	if err != nil {
		return nil, err
	}
	rec.State = next
	return cloneAuthorizationCode(rec), nil
}

func (s *AuthorizationCodeStore) LinkFamily(_ context.Context, code, familyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.codes[code]
	if !ok {
		return errors.New("code not found")
	}
	id := familyID
	rec.IssuedFamilyID = &id
	return nil
}

func (s *AuthorizationCodeStore) LinkAccessToken(_ context.Context, code, jti string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.codes[code]
	if !ok {
		return errors.New("code not found")
	}
	id := jti
	rec.IssuedAccessJTI = &id
	return nil
}

func cloneAuthorizationCode(in *oauthdomain.AuthorizationCodeRecord) *oauthdomain.AuthorizationCodeRecord {
	if in == nil {
		return nil
	}
	out := *in
	out.Scopes = append([]string(nil), in.Scopes...)
	return &out
}
