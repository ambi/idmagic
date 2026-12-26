package ports

// ProvisioningTrigger is the internal lifecycle event that may generate
// ProvisioningTask rows (docs/modules/provisioning/ §deprovision セマンティクス
// trigger 列). It intentionally does not distinguish per-connection
// DeprovisionPolicy outcomes: CaptureLifecycleEvent applies each matching
// connection's own policy to translate trigger into domain.ProvisioningOperation.
type ProvisioningTrigger string

const (
	TriggerUserCreated       ProvisioningTrigger = "user_created"
	TriggerUserAttributes    ProvisioningTrigger = "user_attributes_changed"
	TriggerUserDisabled      ProvisioningTrigger = "user_disabled"
	TriggerUserEnabled       ProvisioningTrigger = "user_enabled"
	TriggerUserDeleted       ProvisioningTrigger = "user_deleted"
	TriggerAssignmentAdded   ProvisioningTrigger = "assignment_added"
	TriggerAssignmentRemoved ProvisioningTrigger = "assignment_removed"
	// Group 側の引き金。push_groups が無効な接続ではプロビジョニングタスクを生まない
	// (translateTrigger が機能フラグで落とす)。
	TriggerGroupCreated    ProvisioningTrigger = "group_created"
	TriggerGroupAttributes ProvisioningTrigger = "group_attributes_changed"
	TriggerGroupDeleted    ProvisioningTrigger = "group_deleted"
	TriggerGroupMembership ProvisioningTrigger = "group_membership_changed"
)
