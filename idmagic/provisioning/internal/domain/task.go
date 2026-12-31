// Package domain implements the Provisioning module's protocol-agnostic
// core business types (docs/modules/provisioning/). Protocol-specific wire
// clients (e.g. SCIM) live in per-protocol feature packages and depend on this
// package, not the other way around (decision 2).
package domain

import (
	"errors"
	"fmt"
	"time"
)

// ProvisioningSourceType is the internal aggregate kind a RemoteResourceLink or
// ProvisioningTask refers to (docs/modules/provisioning/ models.ProvisioningSourceType).
type ProvisioningSourceType string

const (
	SourceTypeUser  ProvisioningSourceType = "user"
	SourceTypeGroup ProvisioningSourceType = "group"
)

func (s ProvisioningSourceType) Valid() bool {
	return s == SourceTypeUser || s == SourceTypeGroup
}

// ProvisioningOperation is the downstream operation a ProvisioningTask applies
// (docs/modules/provisioning/ models.ProvisioningOperation).
type ProvisioningOperation string

const (
	OperationCreate           ProvisioningOperation = "create"
	OperationUpdate           ProvisioningOperation = "update"
	OperationDeactivate       ProvisioningOperation = "deactivate"
	OperationDelete           ProvisioningOperation = "delete"
	OperationMembershipAdd    ProvisioningOperation = "membership_add"
	OperationMembershipRemove ProvisioningOperation = "membership_remove"
)

func (o ProvisioningOperation) Valid() bool {
	switch o {
	case OperationCreate, OperationUpdate, OperationDeactivate, OperationDelete, OperationMembershipAdd, OperationMembershipRemove:
		return true
	}
	return false
}

// ProvisioningTaskStatus is a ProvisioningTaskLifecycle state
// (docs/modules/provisioning/ states.ProvisioningTaskLifecycle). in_flight is
// held for the whole duration of the underlying Jobs-level attempt retry loop;
// there is no separate non-terminal "failed" status.
type ProvisioningTaskStatus string

const (
	TaskPending    ProvisioningTaskStatus = "pending"
	TaskInFlight   ProvisioningTaskStatus = "in_flight"
	TaskSucceeded  ProvisioningTaskStatus = "succeeded"
	TaskDeadLetter ProvisioningTaskStatus = "dead_letter"
)

func (s ProvisioningTaskStatus) Valid() bool {
	switch s {
	case TaskPending, TaskInFlight, TaskSucceeded, TaskDeadLetter:
		return true
	}
	return false
}

// IsProvisioningTaskTerminal reports whether s is one of
// ProvisioningTaskLifecycle's terminal states.
func IsProvisioningTaskTerminal(s ProvisioningTaskStatus) bool {
	return s == TaskSucceeded || s == TaskDeadLetter
}

// ProvisioningTask is the Provisioning module entity that represents
// one task of an internal lifecycle event to a downstream connection
// (docs/modules/provisioning/ models.ProvisioningTask).
type ProvisioningTask struct {
	ID            string                 `json:"id"`
	TenantID      string                 `json:"tenant_id"`
	ConnectionID  string                 `json:"connection_id"`
	SourceType    ProvisioningSourceType `json:"source_type"`
	SourceID      string                 `json:"source_id"`
	SourceVersion int64                  `json:"source_version"`
	Operation     ProvisioningOperation  `json:"operation"`
	Status        ProvisioningTaskStatus `json:"status"`
	JobID         *string                `json:"job_id,omitempty"`
	LastError     *string                `json:"last_error,omitempty"`
	CreatedAt     time.Time              `json:"created_at"`
	UpdatedAt     time.Time              `json:"updated_at"`
	CompletedAt   *time.Time             `json:"completed_at,omitempty"`
}

func (d ProvisioningTask) Validate() error {
	if d.ID == "" || d.TenantID == "" || d.ConnectionID == "" || d.SourceID == "" {
		return errors.New("provisioning: task id, tenant, connection and source are required")
	}
	if !d.SourceType.Valid() {
		return errors.New("provisioning: invalid task source type")
	}
	if !d.Operation.Valid() {
		return errors.New("provisioning: invalid task operation")
	}
	if !d.Status.Valid() {
		return errors.New("provisioning: invalid task status")
	}
	if d.SourceVersion < 1 {
		return errors.New("provisioning: task source_version must be positive")
	}
	return nil
}

// IdempotencyKey はタスクの一意性を定めるキーを返す。
func (d ProvisioningTask) IdempotencyKey() string {
	return fmt.Sprintf("provisioning-task:%s:%s:%s:%s:%d", d.TenantID, d.ConnectionID, d.SourceType, d.SourceID, d.SourceVersion)
}

// DispatchKey は pending のタスクを投入するジョブの重複排除キーを返す。保留後の投入では前のジョブの ID を添え、
// 前のジョブと区別する。ジョブは、自身のキーがこの値と一致するときだけ、このタスクのために投入されたと判断できる。
func (d ProvisioningTask) DispatchKey() string {
	if d.JobID == nil {
		return d.IdempotencyKey()
	}
	return d.IdempotencyKey() + ":" + *d.JobID
}

// ErrOutOfOrderSync is returned by RemoteResourceLink.ApplySync when version is not
// strictly greater than the link's current LastSyncedVersion.
var ErrOutOfOrderSync = errors.New("provisioning: out-of-order or duplicate sync version")

// RemoteResourceLink correlates an idmagic User/Group with the downstream SCIM
// resource it maps to (docs/modules/provisioning/ models.RemoteResourceLink).
type RemoteResourceLink struct {
	ConnectionID string
	TenantID     string
	SourceType   ProvisioningSourceType
	SourceID     string
	RemoteID     string
	ExternalID   string
	ETag         *string
	// Active は下流のリソースを有効として反映したかを表す。インクリメンタル同期は User の有効状態とこれを比べる。
	Active            bool
	LastSyncedVersion int64
	UpdatedAt         time.Time
}

// NewRemoteResourceLink creates a link with no synced version yet; the first
// ApplySync call always succeeds regardless of the version supplied.
func NewRemoteResourceLink(connectionID, tenantID string, sourceType ProvisioningSourceType, sourceID string) *RemoteResourceLink {
	return &RemoteResourceLink{ConnectionID: connectionID, TenantID: tenantID, SourceType: sourceType, SourceID: sourceID}
}

// ApplySync updates the link with a downstream sync result, enforcing
// source_version monotonicity: an out-of-order or repeated version (version <=
// LastSyncedVersion) is rejected and leaves the link unchanged
// (docs/modules/provisioning/ §配送・信頼性の相関の永続化)。
func (l *RemoteResourceLink) ApplySync(version int64, remoteID, externalID string, etag *string, now time.Time) error {
	if l.LastSyncedVersion != 0 && version <= l.LastSyncedVersion {
		return ErrOutOfOrderSync
	}
	l.RemoteID, l.ExternalID, l.ETag, l.LastSyncedVersion, l.UpdatedAt = remoteID, externalID, etag, version, now.UTC()
	return nil
}
