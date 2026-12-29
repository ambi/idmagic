// Package signinpolicy はサインイン条件の定義、検証、評価と保存を組み立てる。
package signinpolicy

import (
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/ambi/idmagic/idmagic/signinpolicy/internal/db_postgres"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
)

type Module struct {
	ApplicationRepo policyports.SignInPolicyRepository
	DefaultRepo     policyports.DefaultSignInPolicyRepository
	AgentRepo       policyports.AgentSignInPolicyRepository
}

func NewPostgresModule(pool postgres.DB) Module {
	return Module{
		ApplicationRepo: &db_postgres.SignInPolicyRepository{Pool: pool},
		DefaultRepo:     &db_postgres.DefaultSignInPolicyRepository{Pool: pool},
		AgentRepo:       &db_postgres.AgentSignInPolicyRepository{Pool: pool},
	}
}
