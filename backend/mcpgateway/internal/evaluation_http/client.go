// Package evaluation_http は、公開契約 POST /resource-access/evaluate を呼ぶ。ワイヤの型は TypeSpec に合わせて
// ここで持ち、サーバーの内部の型を共有しない。
package evaluation_http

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

// Request は一回の評価の入力である。
type Request struct {
	CorrelationID string
	// Resource は要求を受けた上流の resource で、IdMagic は Gateway の上流からこの接続先を選ぶ。
	Resource            string
	Token               string
	Operation           mcpgatewaydomain.Operation
	OperationKey        string
	OperationParameters string
	// GatewayRule はツールの呼び出しの規則の結果で、ほかの方法では nil である (REQ-MCPGATEWAY-017)。
	GatewayRule *rules.Result
	// ToolImpact は規則が宣言したツールの変更度で、空なら送らない (REQ-MCPGATEWAY-017)。
	ToolImpact rules.Impact
	// DPoPProof があれば htm と htu を添える。
	DPoPProof string
	HTU       string
	// TokenExchangeResource があれば、許可とともに交換の許可を求める。
	TokenExchangeResource string
	// ApprovalStart は承認が足りないときに起票を求め、ApprovalRequestID は起票した承認を参照する (REQ-MCPGATEWAY-014)。
	ApprovalStart     bool
	ApprovalRequestID string
}

// ApprovalRequest は、評価が起票したか参照した保留中の承認リクエストである。
type ApprovalRequest struct {
	ID        string
	ExpiresAt time.Time
	// URI は利用者に開かせるアカウントポータルの URL で、https:// の絶対 URL だけを受ける。
	URI string
}

// Result は評価の結果である。Available が偽なら判断はなく、許可として扱わない。
type Result struct {
	// Scope は許可したトークンのスコープで、応答が文字列の scope を持たなければ nil である (REQ-MCPGATEWAY-015)。
	Scope             *string
	Available         bool
	Permitted         bool
	Reasons           []string
	RequestID         string
	RetryAfter        string
	ApprovedOperation *ApprovedOperationUse
	// TokenExchangeGrant は下流宛の交換の根拠で、ログへ出さない。
	TokenExchangeGrant string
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

// Client は機密クライアントの資格情報で評価を呼ぶ。
type Client struct {
	EvaluateURL  string
	ClientID     string
	ClientSecret string
	HTTPClient   *http.Client
}

// Evaluate は判断を求める。通信の失敗と 200 以外と解釈できない応答は、すべて判断なしの結果にする。
// 第二の戻り値は運用者のための原因であり、MCP クライアントへ返さない。
func (c Client) Evaluate(ctx context.Context, in Request) (Result, error) {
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
	if in.TokenExchangeResource != "" {
		form.Set("token_exchange_resource", in.TokenExchangeResource)
	}
	if in.OperationParameters != "" {
		form.Set("operation_parameters", in.OperationParameters)
	}
	if in.OperationKey != "" {
		form.Set("operation_key", in.OperationKey)
	}
	if in.GatewayRule != nil {
		// 文字列、数、真偽値だけの構造なので、符号化は失敗しない。
		encoded, err := json.Marshal(in.GatewayRule)
		if err != nil {
			return Result{}, err
		}
		form.Set("gateway_rule", string(encoded))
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
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.EvaluateURL, strings.NewReader(form.Encode()))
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
		Scope              json.RawMessage `json:"scope"`
		Decision           *bool           `json:"decision"`
		Reasons            []string        `json:"reasons"`
		TokenExchangeGrant string          `json:"token_exchange_grant"`
		ApprovedOperation  *struct {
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
	var scope string
	if len(body.Scope) > 0 && json.Unmarshal(body.Scope, &scope) == nil {
		result.Scope = &scope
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
	result.TokenExchangeGrant = body.TokenExchangeGrant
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
