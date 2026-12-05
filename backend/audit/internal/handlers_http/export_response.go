package handlers_http

import (
	"time"

	auditusecases "github.com/ambi/idmagic/backend/audit/internal/usecases"
)

// exportResponse は監査ログのエクスポートの外部形である。ユースケースの表示用の値を
// そのまま直列化せず、応答に出すフィールドをここで写す。
type exportResponse struct {
	ID           string     `json:"id"`
	Status       string     `json:"status"`
	Scope        string     `json:"scope"`
	Format       string     `json:"format"`
	RequestedBy  string     `json:"requested_by"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	Events       *int       `json:"events,omitempty"`
	ByteSize     *int64     `json:"byte_size,omitempty"`
	ErrorCode    string     `json:"error_code,omitempty"`
	Downloadable bool       `json:"downloadable"`
}

func toExportResponse(v *auditusecases.ExportView) *exportResponse {
	if v == nil {
		return nil
	}
	return &exportResponse{
		ID: v.ID, Status: v.Status, Scope: v.Scope, Format: v.Format, RequestedBy: v.RequestedBy,
		CreatedAt: v.CreatedAt, ExpiresAt: v.ExpiresAt, Events: v.Events, ByteSize: v.ByteSize,
		ErrorCode: v.ErrorCode, Downloadable: v.Downloadable,
	}
}

func toExportResponses(views []*auditusecases.ExportView) []*exportResponse {
	if views == nil {
		return nil
	}
	out := make([]*exportResponse, len(views))
	for i, v := range views {
		out[i] = toExportResponse(v)
	}
	return out
}
