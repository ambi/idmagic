// Package approval_http は、公開契約 POST /resource-access/approval を呼ぶ。ワイヤの型は TypeSpec に合わせて
// ここで持ち、サーバーの内部の型を共有しない。
package approval_http

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

const maxResponseBytes = 1 << 20

// Request は承認の起票と参照と消費の入力である。
type Request struct {
	CorrelationID string
	// Resource は要求を受けた上流の resource で、IdMagic は Gateway の上流からこの接続先を選ぶ。
	Resource            string
	Token               string
	Operation           mcpgatewaydomain.Operation
	OperationKey        string
	OperationParameters string
	// ToolImpact は規則が宣言したツールの変更度で、空なら送らない (REQ-MCPGATEWAY-017)。
	ToolImpact rules.Impact
	// DPoPProof があれば htm と htu を添える。
	DPoPProof string
	HTU       string
	// ApprovalStart は承認が足りないときに起票を求め、ApprovalRequestID は起票した承認を参照する (REQ-MCPGATEWAY-014)。
	ApprovalStart     bool
	ApprovalRequestID string
}

// ApprovalRequest は起票または参照した保留中の承認リクエストである。
type ApprovalRequest struct {
	ID        string
	ExpiresAt time.Time
	// URI は利用者に開かせるアカウントポータルの URL で、https:// の絶対 URL だけを受ける。
	URI string
}

// Result は承認の結果である。Available が偽なら使用を許可しない。
type Result struct {
	Available         bool
	Permitted         bool
	Reasons           []string
	RequestID         string
	RetryAfter        string
	ApprovedOperation *ApprovedOperationUse
	// Remediation は承認に求める明細の JSON のオブジェクトで、MCP クライアントへ返し、ログへ出さない。
	Remediation json.RawMessage
	// ApprovalRequest は不許可の理由が approval_pending のときだけ持つ。
	ApprovalRequest *ApprovalRequest
}

// ApprovedOperationUse は転送前に取得した承認の使用権で、業務の成功を表さない。
type ApprovedOperationUse struct {
	ApprovalRequestID string
	OperationDigest   string
	Replayed          bool
}

// Client は機密クライアントの資格情報で承認の API を呼ぶ。
type Client struct {
	ApprovalURL  string
	ClientID     string
	ClientSecret string
	HTTPClient   *http.Client
}

// Approve は承認の起票、参照または消費を求める。通信の失敗と解釈できない応答では使用を許可しない。
// 第二の戻り値は運用者のための原因であり、MCP クライアントへ返さない。
func (c Client) Approve(ctx context.Context, in Request) (Result, error) {
	form := url.Values{
		"token":         {in.Token},
		"resource":      {in.Resource},
		"resource_type": {in.Operation.ResourceType},
		"resource_id":   {in.Operation.ResourceID},
		"relation":      {in.Operation.Relation},
	}
	if in.DPoPProof != "" {
		form.Set("dpop_proof", in.DPoPProof)
		form.Set("htm", http.MethodPost)
		form.Set("htu", in.HTU)
	}
	if in.OperationParameters != "" {
		form.Set("operation_parameters", in.OperationParameters)
	}
	if in.OperationKey != "" {
		form.Set("operation_key", in.OperationKey)
	}
	if in.ToolImpact != "" {
		form.Set("tool_impact", string(in.ToolImpact))
	}
	if in.ApprovalStart {
		form.Set("approval_start", "true")
	}
	if in.ApprovalRequestID != "" {
		form.Set("approval_request_id", in.ApprovalRequestID)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.ApprovalURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Result{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("X-Request-ID", in.CorrelationID)
	request.SetBasicAuth(c.ClientID, c.ClientSecret)
	response, err := c.HTTPClient.Do(request)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = response.Body.Close() }()
	result := Result{RequestID: response.Header.Get("X-Request-ID")}
	if response.StatusCode != http.StatusOK {
		if response.StatusCode == http.StatusTooManyRequests {
			result.RetryAfter = response.Header.Get("Retry-After")
		}
		return result, fmt.Errorf("evaluation returned status %d", response.StatusCode)
	}
	var body struct {
		Decision          *bool    `json:"decision"`
		Reasons           []string `json:"reasons"`
		ApprovedOperation *struct {
			ApprovalRequestID string `json:"approval_request_id"`
			OperationDigest   string `json:"operation_digest"`
			Replayed          *bool  `json:"replayed"`
		} `json:"approved_operation"`
		AuthorizationRemediation json.RawMessage `json:"authorization_remediation"`
		ApprovalRequest          *struct {
			ID          string    `json:"id"`
			ExpiresAt   time.Time `json:"expires_at"`
			ApprovalURI string    `json:"approval_uri"`
		} `json:"approval_request"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResponseBytes)).Decode(&body); err != nil {
		return result, fmt.Errorf("evaluation response: %w", err)
	}
	if body.Decision == nil {
		return result, fmt.Errorf("evaluation response has no decision")
	}
	if approval := body.ApprovedOperation; approval != nil {
		digest, err := hex.DecodeString(approval.OperationDigest)
		if approval.ApprovalRequestID == "" || err != nil || len(digest) != 32 || approval.Replayed == nil {
			return result, fmt.Errorf("evaluation response has an invalid approved_operation")
		}
		result.ApprovedOperation = &ApprovedOperationUse{
			ApprovalRequestID: approval.ApprovalRequestID, OperationDigest: approval.OperationDigest,
			Replayed: *approval.Replayed,
		}
	}
	if *body.Decision && result.ApprovedOperation == nil {
		return result, fmt.Errorf("approval response has no approved_operation")
	}
	if len(body.AuthorizationRemediation) > 0 {
		remediation, err := compactRemediation(body.AuthorizationRemediation)
		if err != nil {
			return result, err
		}
		result.Remediation = remediation
	}
	if started := body.ApprovalRequest; started != nil {
		uri, err := url.Parse(started.ApprovalURI)
		if *body.Decision || started.ID == "" || started.ExpiresAt.IsZero() || err != nil || uri.Scheme != "https" || uri.Host == "" {
			return result, fmt.Errorf("evaluation response has an invalid approval_request")
		}
		result.ApprovalRequest = &ApprovalRequest{ID: started.ID, ExpiresAt: started.ExpiresAt, URI: started.ApprovalURI}
	}
	result.Available, result.Permitted, result.Reasons = true, *body.Decision, body.Reasons
	return result, nil
}

// compactRemediation は authorization_details に配列を持つ JSON のオブジェクトだけを受け、
// MCP クライアントへ渡す前に空白を除く。形の誤った値は解釈できない応答として扱う。
func compactRemediation(raw json.RawMessage) (json.RawMessage, error) {
	var shape struct {
		AuthorizationDetails []json.RawMessage `json:"authorization_details"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil || shape.AuthorizationDetails == nil {
		return nil, fmt.Errorf("evaluation response has an invalid authorization_remediation")
	}
	var compacted bytes.Buffer
	if err := json.Compact(&compacted, raw); err != nil {
		return nil, fmt.Errorf("evaluation response has an invalid authorization_remediation")
	}
	return compacted.Bytes(), nil
}
