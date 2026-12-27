// Package github_repository は、GitHub Actions の主体に使う公開リポジトリの ID を GitHub の公開 API から読む
// (REQ-WORKLOADIDENTITY-027)。
package github_repository

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"

	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
)

const maxBytes = 1 << 20

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

type Client struct{ client *http.Client }

// NewClient はリダイレクトを追わないクライアントを返す。改名したリポジトリの API は新しい名前へ転送し、
// その ID を入力した名前と組み合わせると、実在しない主体になるためである。
func NewClient() Client {
	return Client{client: tracing.Client("github", safehttp.NewClient(safehttp.Config{
		DialTimeout: 2 * time.Second, TLSTimeout: 2 * time.Second, RequestTimeout: 3 * time.Second,
	}))}
}

// Find は "<所有者>/<リポジトリ>" の公開リポジトリを返す。名前は GitHub が返した表記にする。
func (c Client) Find(ctx context.Context, repository string) (workloaddomain.GitHubRepository, error) {
	owner, name, _ := strings.Cut(repository, "/")
	if !repositoryPattern.MatchString(repository) || strings.Trim(owner, ".") == "" || strings.Trim(name, ".") == "" {
		return workloaddomain.GitHubRepository{}, errors.New("repository must be <owner>/<repository>")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+repository, http.NoBody)
	if err != nil {
		return workloaddomain.GitHubRepository{}, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	response, err := c.client.Do(request)
	if err != nil {
		return workloaddomain.GitHubRepository{}, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return workloaddomain.GitHubRepository{}, errors.New("GitHub did not return the repository")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return workloaddomain.GitHubRepository{}, err
	}
	if len(body) > maxBytes {
		return workloaddomain.GitHubRepository{}, errors.New("the GitHub response is too large")
	}
	var document struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
		Owner    struct {
			ID int64 `json:"id"`
		} `json:"owner"`
	}
	if err := json.Unmarshal(body, &document); err != nil {
		return workloaddomain.GitHubRepository{}, err
	}
	if document.ID <= 0 || document.Owner.ID <= 0 || !strings.EqualFold(document.FullName, repository) {
		return workloaddomain.GitHubRepository{}, errors.New("the GitHub response does not describe the repository")
	}
	return workloaddomain.GitHubRepository{FullName: document.FullName, ID: document.ID, OwnerID: document.Owner.ID}, nil
}
