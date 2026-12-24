package domain

import (
	"github.com/ambi/idmagic/backend/shared/spec"
)

const (
	subIDFormatOpaque = "opaque"
	subIDFormatIssSub = "iss_sub"
)

// VerificationEvent は受信側が要求した検証イベントの内容である（SSF 1.0 の 8.1.4 節）。
type VerificationEvent struct {
	// State は受信側の値をそのまま返す。nil は要求が state を持たないことを表す。
	State *string `json:"state,omitempty"`
}

// StreamUpdatedEvent は、受信側の要求によらない状態の変更の内容である（SSF 1.0 の 8.1.5 節）。
type StreamUpdatedEvent struct {
	Status SsfStreamStatus `json:"status"`
	Reason string          `json:"reason,omitempty"`
}

func (e StreamUpdatedEvent) Validate() error {
	return spec.All(spec.Required("Status", e.Status, spec.Must(SsfStreamStatus.Valid, "ssf stream status is not in enum")))
}

// OpaqueSubjectID は RFC 9493 の opaque の Subject Identifier を返す。
func OpaqueSubjectID(id string) map[string]any {
	return map[string]any{"format": subIDFormatOpaque, "id": id}
}

// IssSubSubjectID は RFC 9493 の iss_sub の Subject Identifier を返す。
func IssSubSubjectID(issuer, subject string) map[string]any {
	return map[string]any{"format": subIDFormatIssSub, "iss": issuer, "sub": subject}
}
