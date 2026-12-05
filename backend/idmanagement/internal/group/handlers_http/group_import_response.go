package handlers_http

import (
	groupusecases "github.com/ambi/idmagic/backend/idmanagement/internal/group/usecases"
)

// groupImportResultResponse は Group の CSV 取り込みの集計の外部形である。
type groupImportResultResponse struct {
	SourceSHA256       string `json:"source_sha256"`
	PreviewJobID       string `json:"preview_job_id,omitempty"`
	TotalRows          int    `json:"total_rows"`
	CreatedRows        int    `json:"created_rows"`
	UpdatedRows        int    `json:"updated_rows"`
	UnchangedRows      int    `json:"unchanged_rows"`
	DeletedRows        int    `json:"deleted_rows"`
	DeletedMemberships int    `json:"deleted_memberships"`
	RejectedRows       int    `json:"rejected_rows"`
	ErrorArtifactRef   string `json:"error_artifact_ref,omitempty"`
	ErrorArtifactSHA   string `json:"error_artifact_sha256,omitempty"`
	ErrorTotal         int    `json:"error_total"`
}

// groupMembershipImportResultResponse は Group の所属の CSV 取り込みの集計の外部形である。
type groupMembershipImportResultResponse struct {
	SourceSHA256     string `json:"source_sha256"`
	PreviewJobID     string `json:"preview_job_id,omitempty"`
	GroupID          string `json:"group_id"`
	TotalRows        int    `json:"total_rows"`
	AddedRows        int    `json:"added_rows"`
	RemovedRows      int    `json:"removed_rows"`
	UnchangedRows    int    `json:"unchanged_rows"`
	RejectedRows     int    `json:"rejected_rows"`
	ErrorArtifactRef string `json:"error_artifact_ref,omitempty"`
	ErrorArtifactSHA string `json:"error_artifact_sha256,omitempty"`
	ErrorTotal       int    `json:"error_total"`
}

// importRowErrorResponse は取り込みの行エラーの外部形であり、Group と所属の取り込みが共有する。
type importRowErrorResponse struct {
	Row    int    `json:"row"`
	Column string `json:"column,omitempty"`
	Code   string `json:"code"`
}

func toGroupImportResultResponse(r groupusecases.GroupImportResult) groupImportResultResponse {
	return groupImportResultResponse{
		SourceSHA256:       r.SourceSHA256,
		PreviewJobID:       r.PreviewJobID,
		TotalRows:          r.TotalRows,
		CreatedRows:        r.CreatedRows,
		UpdatedRows:        r.UpdatedRows,
		UnchangedRows:      r.UnchangedRows,
		DeletedRows:        r.DeletedRows,
		DeletedMemberships: r.DeletedMemberships,
		RejectedRows:       r.RejectedRows,
		ErrorArtifactRef:   r.ErrorArtifactRef,
		ErrorArtifactSHA:   r.ErrorArtifactSHA,
		ErrorTotal:         r.ErrorTotal,
	}
}

func toGroupMembershipImportResultResponse(r groupusecases.GroupMembershipImportResult) groupMembershipImportResultResponse {
	return groupMembershipImportResultResponse{
		SourceSHA256:     r.SourceSHA256,
		PreviewJobID:     r.PreviewJobID,
		GroupID:          r.GroupID,
		TotalRows:        r.TotalRows,
		AddedRows:        r.AddedRows,
		RemovedRows:      r.RemovedRows,
		UnchangedRows:    r.UnchangedRows,
		RejectedRows:     r.RejectedRows,
		ErrorArtifactRef: r.ErrorArtifactRef,
		ErrorArtifactSHA: r.ErrorArtifactSHA,
		ErrorTotal:       r.ErrorTotal,
	}
}

func toGroupImportRowErrorResponses(rows []groupusecases.GroupImportRowError) []importRowErrorResponse {
	if rows == nil {
		return nil
	}
	out := make([]importRowErrorResponse, len(rows))
	for i, row := range rows {
		out[i] = importRowErrorResponse{Row: row.Row, Column: row.Column, Code: row.Code}
	}
	return out
}

func toGroupMembershipImportRowErrorResponses(rows []groupusecases.GroupMembershipImportRowError) []importRowErrorResponse {
	if rows == nil {
		return nil
	}
	out := make([]importRowErrorResponse, len(rows))
	for i, row := range rows {
		out[i] = importRowErrorResponse{Row: row.Row, Column: row.Column, Code: row.Code}
	}
	return out
}
