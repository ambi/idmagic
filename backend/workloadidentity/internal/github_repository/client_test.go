package github_repository

import (
	"net/http"
	"net/http/httptest"
	"testing"

	workloaddomain "github.com/ambi/idmagic/backend/workloadidentity/domain"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

//spec:covers REQ-WORKLOADIDENTITY-027: 公開リポジトリの ID を GitHub の表記の名前とともに返し、別の名前、200 以外、不正な応答と入力を拒否する。
func TestFindReturnsThePublicRepository(t *testing.T) {
	const valid = `{"id":456789,"full_name":"Octo-Org/octo-repo","owner":{"id":123456}}`
	for name, tc := range map[string]struct {
		repository, body string
		status, requests int
		want             workloaddomain.GitHubRepository
	}{
		"canonical name": {"octo-org/octo-repo", valid, http.StatusOK, 1, workloaddomain.GitHubRepository{FullName: "Octo-Org/octo-repo", ID: 456789, OwnerID: 123456}},
		"another name":   {"octo-org/old-name", valid, http.StatusOK, 1, workloaddomain.GitHubRepository{}},
		"private":        {"octo-org/octo-repo", `{"message":"Not Found"}`, http.StatusNotFound, 1, workloaddomain.GitHubRepository{}},
		"renamed":        {"octo-org/octo-repo", valid, http.StatusMovedPermanently, 1, workloaddomain.GitHubRepository{}},
		"no IDs":         {"octo-org/octo-repo", `{"full_name":"octo-org/octo-repo"}`, http.StatusOK, 1, workloaddomain.GitHubRepository{}},
		"not JSON":       {"octo-org/octo-repo", `<html>`, http.StatusOK, 1, workloaddomain.GitHubRepository{}},
		"no owner":       {"octo-repo", valid, http.StatusOK, 0, workloaddomain.GitHubRepository{}},
		"another path":   {"../user", valid, http.StatusOK, 0, workloaddomain.GitHubRepository{}},
		"extra segment":  {"octo-org/octo-repo/actions", valid, http.StatusOK, 0, workloaddomain.GitHubRepository{}},
		"query":          {"octo-org/octo-repo?x=1", valid, http.StatusOK, 0, workloaddomain.GitHubRepository{}},
	} {
		t.Run(name, func(t *testing.T) {
			requests := 0
			client := Client{client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				requests++
				if r.URL.String() != "https://api.github.com/repos/"+tc.repository || r.Header.Get("Authorization") != "" {
					t.Errorf("unexpected request %s %v", r.URL, r.Header)
				}
				recorder := httptest.NewRecorder()
				recorder.WriteHeader(tc.status)
				_, _ = recorder.WriteString(tc.body)
				return recorder.Result(), nil
			})}}
			got, err := client.Find(t.Context(), tc.repository)
			if got != tc.want || (err == nil) != (tc.want != workloaddomain.GitHubRepository{}) || requests != tc.requests {
				t.Fatalf("got=%v err=%v requests=%d, want %v with %d requests", got, err, requests, tc.want, tc.requests)
			}
		})
	}
}
