// Package testing_signinpolicy は、テストの準備としてサインインポリシーを置く。すでにあれば全体を置き換える。
package testing_signinpolicy

import (
	"context"

	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
)

// PutApplication は、Application のサインインポリシーを置く。
func PutApplication(ctx context.Context, policies policyports.SignInPolicyRepository, policy *policydomain.AppSignInPolicy) error {
	_, err := policies.Update(ctx, policy.TenantID, policy.ApplicationID, func(*policydomain.AppSignInPolicy) (*policydomain.AppSignInPolicy, error) {
		return policy, nil
	})
	return err
}

// PutDefault は、テナントのデフォルトのサインインポリシーを置く。
func PutDefault(ctx context.Context, policies policyports.DefaultSignInPolicyRepository, policy *policydomain.TenantDefaultSignInPolicy) error {
	_, err := policies.Update(ctx, policy.TenantID, func(*policydomain.TenantDefaultSignInPolicy) (*policydomain.TenantDefaultSignInPolicy, error) {
		return policy, nil
	})
	return err
}
