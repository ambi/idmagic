import { type BundleFormState, emptyBundleForm } from './AdminWorkloadIdentityShared'

// TrustBundleTemplate は登録の入力の初期値を持つ発行元である (REQ-WORKLOADIDENTITY-025)。
export type TrustBundleTemplate = 'github' | 'gitlab' | 'kubernetes' | 'spiffe'

const TEMPLATE_VALUES: Record<TrustBundleTemplate, Partial<BundleFormState>> = {
  github: {
    name: 'GitHub Actions',
    issuer: 'https://token.actions.githubusercontent.com',
    trustDomain: 'token.actions.githubusercontent.com',
    jwksUri: 'https://token.actions.githubusercontent.com/.well-known/jwks',
  },
  gitlab: {
    name: 'GitLab CI',
    issuer: 'https://gitlab.com',
    trustDomain: 'gitlab.com',
    jwksUri: 'https://gitlab.com/oauth/discovery/keys',
  },
  kubernetes: { name: 'Kubernetes' },
  spiffe: { name: 'SPIFFE', profile: 'spiffe' },
}

export function templateForm(
  template: TrustBundleTemplate | 'none',
  tenantIssuer: string,
): BundleFormState {
  if (template === 'none') return emptyBundleForm
  return { ...emptyBundleForm, acceptedAudiences: tenantIssuer, ...TEMPLATE_VALUES[template] }
}
