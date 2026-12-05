package handlers_http

import (
	"time"

	directorydomain "github.com/ambi/idmagic/backend/sourcing/internal/directory/domain"
)

// disableThresholdsResponse は無効化の保護の閾値の外部形であり、接続と実行の応答へ埋め込む。
type disableThresholdsResponse struct {
	Count   int `json:"accidental_deletion_count_threshold"`
	Percent int `json:"accidental_deletion_percent_threshold"`
}

// passwordChallengeResponse は Connector へ配送するパスワード検証の要求である。照合の状態と
// 結果は Connector へ返さない。
type passwordChallengeResponse struct {
	ID               string    `json:"id"`
	TenantID         string    `json:"tenant_id"`
	ConnectorID      string    `json:"connector_id"`
	KeyID            string    `json:"key_id"`
	ExpiresAt        time.Time `json:"expires_at"`
	EncryptedRequest string    `json:"encrypted_request"`
}

type itemResultResponse struct {
	ExternalID string                      `json:"external_id"`
	Outcome    directorydomain.ItemOutcome `json:"outcome"`
	Error      string                      `json:"error,omitempty"`
}

func toDisableThresholdsResponse(t directorydomain.DisableThresholds) disableThresholdsResponse {
	return disableThresholdsResponse{Count: t.Count, Percent: t.Percent}
}

func toPasswordChallengeResponse(c *directorydomain.PasswordChallenge) *passwordChallengeResponse {
	if c == nil {
		return nil
	}
	return &passwordChallengeResponse{
		ID: c.ID, TenantID: c.TenantID, ConnectorID: c.ConnectorID, KeyID: c.KeyID,
		ExpiresAt: c.ExpiresAt, EncryptedRequest: c.EncryptedRequest,
	}
}

func toItemResultResponses(results []directorydomain.ItemResult) []itemResultResponse {
	if results == nil {
		return nil
	}
	out := make([]itemResultResponse, len(results))
	for i, r := range results {
		out[i] = itemResultResponse{ExternalID: r.ExternalID, Outcome: r.Outcome, Error: r.Error}
	}
	return out
}
