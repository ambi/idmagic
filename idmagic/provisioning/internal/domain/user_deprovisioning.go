package domain

// UserDisableEffect は、User を無効化したときに接続が行うことを表す。
type UserDisableEffect string

const (
	// DisableDeactivates は、下流のリソースを停止するタスクを作る。
	DisableDeactivates UserDisableEffect = "deactivate"
	// DisablePaused は、接続が無効か隔離中のため、再開するまで何も送らない。
	DisablePaused UserDisableEffect = "paused"
	// DisableNone は、適用範囲の外か、無効化の機能が無効のため、何もしない。
	DisableNone UserDisableEffect = "none"
)

// DisableEffectOn は、適用範囲に inScope で含まれる User を無効化したときに接続が行うことを返す。
func (c ProvisioningConnection) DisableEffectOn(inScope bool) UserDisableEffect {
	switch {
	case !inScope || !c.FeatureFlags.DeactivateUsers:
		return DisableNone
	case !c.CanProvision():
		return DisablePaused
	default:
		return DisableDeactivates
	}
}

// UserDownstreamState は、最後の反映の時点で下流にあるリソースの状態を表す。
type UserDownstreamState string

const (
	DownstreamAbsent   UserDownstreamState = "absent"
	DownstreamActive   UserDownstreamState = "active"
	DownstreamInactive UserDownstreamState = "inactive"
)

// DownstreamStateOf は、リンクが記録する下流の状態を返す。リンクがなければ下流に何もない。
func DownstreamStateOf(link *RemoteResourceLink) UserDownstreamState {
	switch {
	case link == nil:
		return DownstreamAbsent
	case link.Active:
		return DownstreamActive
	default:
		return DownstreamInactive
	}
}

// UserDeprovisioningState は、いまの User の停止が一つの接続にどこまで反映されたかを表す。
type UserDeprovisioningState string

const (
	DeprovisioningNotStopped UserDeprovisioningState = "not_stopped"
	DeprovisioningNoRecord   UserDeprovisioningState = "no_record"
	DeprovisioningPending    UserDeprovisioningState = "pending"
	DeprovisioningInFlight   UserDeprovisioningState = "in_flight"
	DeprovisioningSucceeded  UserDeprovisioningState = "succeeded"
	DeprovisioningFailed     UserDeprovisioningState = "failed"
)

// DeprovisioningStateOf は、いまの停止に対する最新のタスクから反映の状況を返す。stopped は User が有効でないことを表す。
// 成功と読むのは、succeeded のタスクがあるときだけである。
func DeprovisioningStateOf(stopped bool, task *ProvisioningTask) UserDeprovisioningState {
	if !stopped {
		return DeprovisioningNotStopped
	}
	if task == nil {
		return DeprovisioningNoRecord
	}
	switch task.Status {
	case TaskInFlight:
		return DeprovisioningInFlight
	case TaskSucceeded:
		return DeprovisioningSucceeded
	case TaskDeadLetter:
		return DeprovisioningFailed
	case TaskPending:
	}
	return DeprovisioningPending
}
