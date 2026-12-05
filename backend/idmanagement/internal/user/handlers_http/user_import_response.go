package handlers_http

import (
	userusecases "github.com/ambi/idmagic/backend/idmanagement/internal/user/usecases"
)

// userImportResultResponse は User の CSV 取り込みの集計の外部形である。ジョブに保存する
// 結果の形とは独立に、応答のフィールドをここで定める。
type userImportResultResponse struct {
	SourceSHA256     string `json:"source_sha256"`
	PreviewJobID     string `json:"preview_job_id,omitempty"`
	TotalRows        int    `json:"total_rows"`
	CreatedRows      int    `json:"created_rows"`
	UpdatedRows      int    `json:"updated_rows"`
	UnchangedRows    int    `json:"unchanged_rows"`
	AcceptedRows     int    `json:"accepted_rows,omitempty"`
	RejectedRows     int    `json:"rejected_rows"`
	ErrorArtifactRef string `json:"error_artifact_ref,omitempty"`
	ErrorArtifactSHA string `json:"error_artifact_sha256,omitempty"`
	ErrorTotal       int    `json:"error_total"`
}

type userImportRowErrorResponse struct {
	Row    int    `json:"row"`
	Column string `json:"column,omitempty"`
	Code   string `json:"code"`
}

func toUserImportResultResponse(r userusecases.UserImportResult) userImportResultResponse {
	return userImportResultResponse{
		SourceSHA256:     r.SourceSHA256,
		PreviewJobID:     r.PreviewJobID,
		TotalRows:        r.TotalRows,
		CreatedRows:      r.CreatedRows,
		UpdatedRows:      r.UpdatedRows,
		UnchangedRows:    r.UnchangedRows,
		AcceptedRows:     r.AcceptedRows,
		RejectedRows:     r.RejectedRows,
		ErrorArtifactRef: r.ErrorArtifactRef,
		ErrorArtifactSHA: r.ErrorArtifactSHA,
		ErrorTotal:       r.ErrorTotal,
	}
}

func toUserImportRowErrorResponses(rows []userusecases.UserImportRowError) []userImportRowErrorResponse {
	if rows == nil {
		return nil
	}
	out := make([]userImportRowErrorResponse, len(rows))
	for i, row := range rows {
		out[i] = userImportRowErrorResponse{Row: row.Row, Column: row.Column, Code: row.Code}
	}
	return out
}
