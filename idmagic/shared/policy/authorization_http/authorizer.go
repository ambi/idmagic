package authorization_http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"
)

type Remote struct {
	Endpoint string
	Client   *http.Client
}

func NewRemote(endpoint string) *Remote {
	return &Remote{
		Endpoint: strings.TrimRight(endpoint, "/") + "/access/v1/evaluation",
		Client:   &http.Client{Timeout: 2 * time.Second, Transport: tracing.Transport("authorizer", nil), CheckRedirect: safehttp.RefuseRedirect},
	}
}

func (r *Remote) Authorize(ctx context.Context, input spec.AuthZRequest) (spec.AuthZResponse, error) {
	body, err := json.Marshal(evaluationRequest{
		Subject: input.Subject,
		Action:  evaluationAction{Name: input.Action},
		Resource: evaluationResource{
			Type: input.Resource.Type, ID: input.Resource.ID, Properties: input.Resource.Properties,
		},
		Context: input.Context,
	})
	if err != nil {
		return spec.AuthZResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.Endpoint, bytes.NewReader(body))
	if err != nil {
		return spec.AuthZResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.Client.Do(req)
	if err != nil {
		return spec.AuthZResponse{}, fmt.Errorf("authzen request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return spec.AuthZResponse{}, fmt.Errorf("authzen response %d: %s", resp.StatusCode, strings.TrimSpace(string(message)))
	}
	var wire struct {
		Decision *bool `json:"decision"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&wire); err != nil {
		return spec.AuthZResponse{}, fmt.Errorf("authzen decode: %w", err)
	}
	if wire.Decision == nil {
		return spec.AuthZResponse{}, errors.New("authzen response missing boolean decision")
	}
	if !*wire.Decision {
		return spec.AuthZResponse{Reasons: []string{"remote_policy_denied"}}, nil
	}
	return spec.AuthZResponse{Permit: true}, nil
}

// 外部の表現はここに閉じ、ローカル評価器と共有するポートへ持ち込まない。
type evaluationRequest struct {
	Subject  spec.AuthZSubject  `json:"subject"`
	Action   evaluationAction   `json:"action"`
	Resource evaluationResource `json:"resource"`
	Context  spec.AuthZContext  `json:"context,omitzero"`
}

type evaluationAction struct {
	Name string `json:"name"`
}

type evaluationResource struct {
	Type       string                  `json:"type"`
	ID         string                  `json:"id"`
	Properties spec.AuthZResourceProps `json:"properties,omitzero"`
}
