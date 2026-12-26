// Package db_memory は UpstreamOAuth のメモリの保存先である。開発とテストに使い、暗号化しない。
package db_memory

import (
	"bytes"
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/ports"
)

// Store は三つのリポジトリを一つのロックで実装する。コネクタの削除が接続を消すためである。
type Store struct {
	mu          sync.Mutex
	connectors  map[string]upstreamoauthdomain.Connector
	connections map[string]connectionRow
	attempts    map[string]upstreamoauthdomain.ConnectionAttempt
	subjects    map[string]subjectState
}

type subjectState struct {
	status string
	at     time.Time
}

type connectionRow struct {
	upstreamoauthdomain.Connection
	leaseUntil *time.Time
}

// NewStore は空の保存先を返す。
func NewStore() *Store {
	return &Store{connectors: map[string]upstreamoauthdomain.Connector{}, connections: map[string]connectionRow{}, attempts: map[string]upstreamoauthdomain.ConnectionAttempt{}, subjects: map[string]subjectState{}}
}

func (s *Store) active(tenantID, userID string) bool {
	state, ok := s.subjects[tenantID+"/"+userID]
	return !ok || state.status == "active"
}

func (s *Store) Active(_ context.Context, tenantID, userID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active(tenantID, userID), nil
}

func (s *Store) Apply(_ context.Context, tenantID, userID, status string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := tenantID + "/" + userID
	old := s.subjects[key]
	if old.status == "purged" || (status != "purged" && (at.Before(old.at) || (at.Equal(old.at) && (status != "disabled" || old.status != "active")))) {
		return nil
	}
	s.subjects[key] = subjectState{status: status, at: at}
	if status != "active" {
		for id, attempt := range s.attempts {
			if attempt.TenantID == tenantID && attempt.UserID == userID {
				delete(s.attempts, id)
			}
		}
	}
	if status == "purged" {
		for id, connection := range s.connections {
			if connection.TenantID == tenantID && connection.UserID == userID {
				delete(s.connections, id)
			}
		}
	}
	return nil
}

// Connectors はコネクタのリポジトリを返す。
func (s *Store) Connectors() upstreamoauthports.ConnectorRepository { return connectorRepo{s} }

// Connections は接続のリポジトリを返す。
func (s *Store) Connections() upstreamoauthports.ConnectionRepository { return connectionRepo{s} }

// Attempts は連携の保存先を返す。
func (s *Store) Attempts() upstreamoauthports.AttemptStore { return attemptStore{s} }

type connectorRepo struct{ s *Store }

func (r connectorRepo) Create(_ context.Context, connector *upstreamoauthdomain.Connector) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if r.s.nameTaken(connector) {
		return upstreamoauthports.ErrConnectorConflict
	}
	r.s.connectors[connector.ID] = cloneConnector(*connector)
	return nil
}

func (s *Store) nameTaken(connector *upstreamoauthdomain.Connector) bool {
	for _, existing := range s.connectors {
		if existing.TenantID == connector.TenantID && existing.Name == connector.Name && existing.ID != connector.ID {
			return true
		}
	}
	return false
}

func (r connectorRepo) Update(_ context.Context, connector *upstreamoauthdomain.Connector) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	existing, ok := r.s.connectors[connector.ID]
	if !ok || existing.TenantID != connector.TenantID || existing.Version != connector.Version || r.s.nameTaken(connector) {
		return upstreamoauthports.ErrConnectorConflict
	}
	connector.Version++
	r.s.connectors[connector.ID] = cloneConnector(*connector)
	return nil
}

func (r connectorRepo) Find(_ context.Context, tenantID, id string) (*upstreamoauthdomain.Connector, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	existing, ok := r.s.connectors[id]
	if !ok || existing.TenantID != tenantID {
		return nil, nil
	}
	clone := cloneConnector(existing)
	return &clone, nil
}

func (r connectorRepo) List(_ context.Context, tenantID string) ([]*upstreamoauthdomain.Connector, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	result := []*upstreamoauthdomain.Connector{}
	for _, existing := range r.s.connectors {
		if existing.TenantID == tenantID {
			clone := cloneConnector(existing)
			result = append(result, &clone)
		}
	}
	slices.SortFunc(result, func(a, b *upstreamoauthdomain.Connector) int { return strings.Compare(a.Name, b.Name) })
	return result, nil
}

func (r connectorRepo) Delete(_ context.Context, tenantID, id string) (bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	existing, ok := r.s.connectors[id]
	if !ok || existing.TenantID != tenantID {
		return false, nil
	}
	delete(r.s.connectors, id)
	for key, row := range r.s.connections {
		if row.ConnectorID == id {
			delete(r.s.connections, key)
		}
	}
	for key, attempt := range r.s.attempts {
		if attempt.ConnectorID == id {
			delete(r.s.attempts, key)
		}
	}
	return true, nil
}

func cloneConnector(c upstreamoauthdomain.Connector) upstreamoauthdomain.Connector {
	c.AllowedScopes = slices.Clone(c.AllowedScopes)
	return c
}

type connectionRepo struct{ s *Store }

func connectionKey(tenantID, connectorID, userID string) string {
	return tenantID + "/" + connectorID + "/" + userID
}

func (r connectionRepo) Find(_ context.Context, tenantID, connectorID, userID string) (*upstreamoauthdomain.Connection, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	row, ok := r.s.connections[connectionKey(tenantID, connectorID, userID)]
	if !ok {
		return nil, nil
	}
	clone := row.Connection
	clone.GrantedScopes = slices.Clone(clone.GrantedScopes)
	return &clone, nil
}

func (r connectionRepo) ListByUser(_ context.Context, tenantID, userID string) ([]*upstreamoauthdomain.Connection, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	result := []*upstreamoauthdomain.Connection{}
	for _, row := range r.s.connections {
		if row.TenantID == tenantID && row.UserID == userID {
			clone := row.Connection
			result = append(result, &clone)
		}
	}
	return result, nil
}

func (r connectionRepo) ListUsages(_ context.Context, tenantID string) ([]upstreamoauthdomain.ConnectionUsage, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	result := []upstreamoauthdomain.ConnectionUsage{}
	for _, row := range r.s.connections {
		if row.TenantID == tenantID {
			result = append(result, upstreamoauthdomain.ConnectionUsage{ConnectorID: row.ConnectorID, UserID: row.UserID, LastUsedAt: row.LastUsedAt})
		}
	}
	slices.SortFunc(result, func(a, b upstreamoauthdomain.ConnectionUsage) int {
		return cmp.Or(strings.Compare(a.UserID, b.UserID), strings.Compare(a.ConnectorID, b.ConnectorID))
	})
	return result, nil
}

func (r connectionRepo) SaveLinked(_ context.Context, connection *upstreamoauthdomain.Connection) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if !r.s.active(connection.TenantID, connection.UserID) || r.s.subjects[connection.TenantID+"/"+connection.UserID].at.After(connection.UpdatedAt) {
		return upstreamoauthports.ErrSubjectInactive
	}
	key := connectionKey(connection.TenantID, connection.ConnectorID, connection.UserID)
	row := connectionRow{Connection: *connection}
	row.TokenVersion = 1
	if existing, ok := r.s.connections[key]; ok {
		row.ID, row.CreatedAt, row.LastUsedAt = existing.ID, existing.CreatedAt, existing.LastUsedAt
		row.TokenVersion = existing.TokenVersion + 1
	}
	r.s.connections[key] = row
	return nil
}

func (s *Store) rowByID(tenantID, id string) (string, connectionRow, bool) {
	for key, row := range s.connections {
		if row.ID == id && row.TenantID == tenantID {
			return key, row, true
		}
	}
	return "", connectionRow{}, false
}

func (r connectionRepo) AcquireRefreshLease(_ context.Context, tenantID, id string, tokenVersion int64, now, until time.Time) (bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	key, row, ok := r.s.rowByID(tenantID, id)
	if !ok || row.TokenVersion != tokenVersion || (row.leaseUntil != nil && row.leaseUntil.After(now)) {
		return false, nil
	}
	row.leaseUntil = &until
	r.s.connections[key] = row
	return true, nil
}

func (r connectionRepo) ReleaseRefreshLease(_ context.Context, tenantID, id string, tokenVersion int64) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if key, row, ok := r.s.rowByID(tenantID, id); ok && row.TokenVersion == tokenVersion {
		row.leaseUntil = nil
		r.s.connections[key] = row
	}
	return nil
}

func (r connectionRepo) StoreRefreshed(_ context.Context, connection *upstreamoauthdomain.Connection, tokenVersion int64) (bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	key, row, ok := r.s.rowByID(connection.TenantID, connection.ID)
	if !ok || row.TokenVersion != tokenVersion {
		return false, nil
	}
	row.AccessToken, row.RefreshToken, row.ExpiresAt = connection.AccessToken, connection.RefreshToken, connection.ExpiresAt
	row.GrantedScopes, row.UpdatedAt = connection.GrantedScopes, connection.UpdatedAt
	row.TokenVersion++
	row.leaseUntil = nil
	r.s.connections[key] = row
	return true, nil
}

func (r connectionRepo) MarkReauthorizationRequired(_ context.Context, tenantID, id string, tokenVersion int64, now time.Time) (bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	key, row, ok := r.s.rowByID(tenantID, id)
	if !ok || row.TokenVersion != tokenVersion {
		return false, nil
	}
	row.Status = upstreamoauthdomain.ConnectionReauthorizationRequired
	row.AccessToken, row.RefreshToken, row.ExpiresAt, row.leaseUntil = "", "", nil, nil
	row.TokenVersion++
	row.UpdatedAt = now
	r.s.connections[key] = row
	return true, nil
}

func (r connectionRepo) TouchLastUsed(_ context.Context, tenantID, id string, now time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if key, row, ok := r.s.rowByID(tenantID, id); ok {
		row.LastUsedAt = &now
		r.s.connections[key] = row
	}
	return nil
}

func (r connectionRepo) Delete(_ context.Context, tenantID, connectorID, userID string) (*upstreamoauthdomain.Connection, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	key := connectionKey(tenantID, connectorID, userID)
	row, ok := r.s.connections[key]
	if !ok {
		return nil, nil
	}
	delete(r.s.connections, key)
	return &row.Connection, nil
}

type attemptStore struct{ s *Store }

func (a attemptStore) Save(_ context.Context, attempt *upstreamoauthdomain.ConnectionAttempt, _ time.Time) error {
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	if !a.s.active(attempt.TenantID, attempt.UserID) {
		return upstreamoauthports.ErrSubjectInactive
	}
	a.s.attempts[connectionKey(attempt.TenantID, attempt.ConnectorID, attempt.UserID)] = *attempt
	return nil
}

func (a attemptStore) Consume(_ context.Context, tenantID, connectorID, userID string, stateHash []byte, now time.Time) (*upstreamoauthdomain.ConnectionAttempt, error) {
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	key := connectionKey(tenantID, connectorID, userID)
	attempt, ok := a.s.attempts[key]
	if !ok || !bytes.Equal(attempt.StateHash, stateHash) || !attempt.ExpiresAt.After(now) {
		return nil, nil
	}
	delete(a.s.attempts, key)
	return &attempt, nil
}
