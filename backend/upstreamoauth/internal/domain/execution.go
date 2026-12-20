package domain

import (
	"errors"
	"net/url"
	"strings"
)

// MaxRequestBodyBytes は代理実行の本文の上限である
// (REQ-UPSTREAMOAUTH-009、REQ-UPSTREAMOAUTH-011)。
const (
	MaxRequestBodyBytes = 1 << 20
)

// ErrInvalidExecutionRequest は要求の形が REQ-UPSTREAMOAUTH-009 を満たさないことを表す。
var ErrInvalidExecutionRequest = errors.New("invalid execution request")

// CallerToken は失効の判定まで済ませた呼び出し元のトークンである。
type CallerToken struct {
	Subject       string
	ClientID      string
	PrincipalType string
	AgentID       string
	AgentChain    []string
}

// ActingAgent は要求を行う Agent を返す。Agent を伴わなければ空を返す。
func (t CallerToken) ActingAgent() string {
	if t.AgentID != "" {
		return t.AgentID
	}
	if len(t.AgentChain) > 0 {
		return t.AgentChain[len(t.AgentChain)-1]
	}
	return ""
}

const (
	ReasonRuleMismatch      = "rule_mismatch"
	ReasonScopeInsufficient = "scope_insufficient"
)

// AuthorizeMCPSubject は Gateway で検証済みのトークンの主体が本人であることを確かめる。
func AuthorizeMCPSubject(token CallerToken) string {
	if token.Subject == "" || token.Subject == token.ClientID || token.PrincipalType != "" {
		return "not_user"
	}
	return ""
}

// ParseExecutionTarget は解釈の揺れる URL を拒否する (REQ-UPSTREAMOAUTH-009)。上流と Vault で
// パスの解釈が分かれると、規則を通った要求が別の資源へ届く。
func ParseExecutionTarget(raw string) (*url.URL, error) {
	lowered := strings.ToLower(raw)
	for _, ambiguous := range []string{"\\", "%2f", "%5c", "%2e", "%00", "\t", "\n", "\r"} {
		if strings.Contains(lowered, ambiguous) {
			return nil, ErrInvalidExecutionRequest
		}
	}
	target, err := parseOutboundURL(raw)
	if err != nil {
		return nil, ErrInvalidExecutionRequest
	}
	for segment := range strings.SplitSeq(target.Path, "/") {
		if segment == "." || segment == ".." {
			return nil, ErrInvalidExecutionRequest
		}
	}
	return target, nil
}
