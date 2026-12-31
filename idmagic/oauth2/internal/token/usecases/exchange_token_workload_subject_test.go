package usecases

import (
	"context"
	"reflect"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// workload は、交換後のトークンの主体を得たワークロードを示す。actor_token の値を引き継ぐと、
// 主体と関わりのないワークロードを主体として示す。
//
//spec:covers REQ-OAUTH2-148: 交換は subject_token の workload を同じ値で引き継ぎ、actor_token の workload は subject_token が持たないときも載せない。
func TestExchangeTokenInheritsTheWorkloadOfTheSubjectOnly(t *testing.T) {
	subjectWorkload := &oauthdomain.WorkloadSubject{Issuer: "https://issuer.example", Subject: "subject-workload"}
	actorWorkload := &oauthdomain.WorkloadSubject{Issuer: "https://issuer.example", Subject: "actor-workload"}
	for name, tc := range map[string]struct {
		subject, want *oauthdomain.WorkloadSubject
	}{
		"subject_token が持つ":   {subjectWorkload, subjectWorkload},
		"subject_token が持たない": {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			issuer := &recordingIssuer{}
			deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
				"subj":  {Active: true, Sub: pgstore.ID("user-1"), Scope: "read", Workload: tc.subject},
				"actor": {Active: true, Sub: "svc-actor", Scope: "read", Workload: actorWorkload},
			})
			if _, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
				ClientID: "client", SubjectToken: "subj", ActorToken: "actor", Resource: []string{"https://api.example"},
			}, time.Now().UTC()); err != nil {
				t.Fatalf("ExchangeToken: %v", err)
			}
			if !reflect.DeepEqual(issuer.lastInput.Workload, tc.want) {
				t.Fatalf("workload=%+v, want %+v", issuer.lastInput.Workload, tc.want)
			}
		})
	}
}
