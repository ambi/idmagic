package domain

import (
	"errors"
	"testing"
)

//spec:covers REQ-WORKLOADIDENTITY-020: ID のないポリシーに新しい ID を与え、指定した既存の ID を保ち、未知と重複の ID を拒否する
func TestAssignWAGPolicyIDs(t *testing.T) {
	issued := 0
	newID := func() (string, error) {
		issued++
		return []string{"", "new-1", "new-2"}[issued], nil
	}
	current := []WAGPolicy{{ID: "kept", Resource: "https://a.example/"}, {ID: "removed", Resource: "https://b.example/"}}
	next, err := AssignWAGPolicyIDs(current, []WAGPolicy{{ID: "kept", Resource: "https://a.example/changed"}, {Resource: "https://c.example/"}}, newID)
	if err != nil || len(next) != 2 || next[0].ID != "kept" || next[0].Resource != "https://a.example/changed" || next[1].ID != "new-1" {
		t.Fatalf("next=%+v err=%v", next, err)
	}
	for name, policies := range map[string][]WAGPolicy{
		"unknown":   {{ID: "elsewhere"}},
		"duplicate": {{ID: "kept"}, {ID: "kept"}},
	} {
		if _, err := AssignWAGPolicyIDs(current, policies, newID); !errors.Is(err, ErrInvalidWAGProvider) {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
	if _, err := AssignWAGPolicyIDs(nil, []WAGPolicy{{ID: "kept"}}, newID); !errors.Is(err, ErrInvalidWAGProvider) {
		t.Fatalf("an id on creation: err=%v", err)
	}
	failure := errors.New("no randomness")
	if _, err := AssignWAGPolicyIDs(nil, []WAGPolicy{{}}, func() (string, error) { return "", failure }); !errors.Is(err, failure) {
		t.Fatalf("id source failure: err=%v", err)
	}
}

//spec:covers REQ-WORKLOADIDENTITY-020: 保存する発行ポリシーは空でない一意な ID を持つ
func TestWAGProviderRequiresPolicyIDs(t *testing.T) {
	policy := WAGPolicy{ID: "one", Resource: "https://mcp.example/", Scopes: []string{"read"}}
	provider := WAGProvider{Name: "p", Issuer: "https://issuer.example", Profile: WAGProfileGeneric, Policies: []WAGPolicy{policy}}
	if err := provider.Validate(); err != nil {
		t.Fatal(err)
	}
	unnamed := policy
	unnamed.ID = ""
	for name, policies := range map[string][]WAGPolicy{"empty": {unnamed}, "duplicate": {policy, policy}} {
		invalid := provider
		invalid.Policies = policies
		if err := invalid.Validate(); !errors.Is(err, ErrInvalidWAGProvider) {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
}
