package domain

import "time"

// UserRiskRaised は、利用者のリスクの水準か理由が増えたことを、変わった後の値で記録する。
type UserRiskRaised struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	UserID      string    `json:"userId"`
	RiskLevel   string    `json:"riskLevel"`
	RiskReasons []string  `json:"riskReasons"`
}

func (e *UserRiskRaised) EventType() string     { return "UserRiskRaised" }
func (e *UserRiskRaised) OccurredAt() time.Time { return e.At }

// UserRiskCleared は、利用者のリスクを解消したことを記録する。ActorUserID は、パスワードの変更と
// 再設定では本人、解除では管理者である。
type UserRiskCleared struct {
	At                time.Time `json:"-"`
	TenantID          string    `json:"tenantId"`
	UserID            string    `json:"userId"`
	ActorUserID       string    `json:"actorUserId"`
	Remediation       string    `json:"remediation"`
	PreviousRiskLevel string    `json:"previousRiskLevel"`
}

func (e *UserRiskCleared) EventType() string     { return "UserRiskCleared" }
func (e *UserRiskCleared) OccurredAt() time.Time { return e.At }
