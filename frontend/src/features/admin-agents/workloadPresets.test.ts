import { describe, expect, it } from 'bun:test'
import type { WorkloadTrustBundle } from '../../types'
import {
  emptyPresetValues,
  githubSubject,
  type PresetValues,
  presetExample,
  presetTarget,
  resolveTrustBundle,
  subjectPart,
} from './workloadPresets'

const bundle = (patch: Partial<WorkloadTrustBundle>): WorkloadTrustBundle => ({
  id: 'tb-1',
  tenant_id: 'tenant-1',
  name: 'Provider',
  profile: 'oidc',
  trust_domain: 'label',
  issuer: 'https://gitlab.com',
  has_inline_jwks: false,
  accepted_audiences: ['https://idp.example/realms/acme'],
  max_subject_token_ttl_seconds: 900,
  status: 'enabled',
  created_at: '',
  ...patch,
})

const values = (patch: Partial<PresetValues>): PresetValues => ({
  ...emptyPresetValues,
  ...patch,
})

const context = {
  tenantIssuer: 'https://idp.example/realms/acme',
  tokenEndpoint: 'https://idp.example/realms/acme/token',
  clientID: 'client-1',
  resources: ['https://docs.example/mcp'],
  maxTTLSeconds: 900,
}

describe('workload presets', () => {
  //spec:covers REQ-IDMANAGEMENT-118: 主体の部分は glob の記号、区切りの「:」、空白を拒否し、slash は許した欄だけで受け付ける。
  it('accepts only exact subject parts', () => {
    for (const value of ['', ' ', 'a b', 'a:b', '*', 'a?', '[a]', 'a\\b'])
      expect(subjectPart(value, true)).toBe(false)
    expect(subjectPart('feature/login', true)).toBe(true)
    expect(subjectPart('feature/login', false)).toBe(false)
    expect(subjectPart(' prod ', false)).toBe(true)
  })

  //spec:covers REQ-IDMANAGEMENT-118: GitHub Actions の主体は所有者とリポジトリの ID を含み、ブランチか environment の一方で終わる。
  it('builds the immutable GitHub Actions subject', () => {
    const repository = {
      githubOwner: 'octo-org',
      githubOwnerID: '123456',
      githubRepository: 'octo-repo',
      githubRepositoryID: '456789',
    }
    expect(githubSubject(values({ ...repository, githubBranch: 'main' }))).toBe(
      'repo:octo-org@123456/octo-repo@456789:ref:refs/heads/main',
    )
    expect(
      githubSubject(
        values({ ...repository, githubCondition: 'environment', githubEnvironment: 'prod' }),
      ),
    ).toBe('repo:octo-org@123456/octo-repo@456789:environment:prod')
  })

  //spec:covers REQ-IDMANAGEMENT-118: GitLab CI と Kubernetes の主体と、作る連携先のラベルを入力から決める。
  it('derives the GitLab and Kubernetes targets', () => {
    expect(
      presetTarget(
        'gitlab',
        values({ gitlabProjectPath: 'group/sub/project', gitlabBranch: 'main' }),
        undefined,
      ),
    ).toEqual({
      profile: 'oidc',
      issuer: 'https://gitlab.com',
      trustDomain: 'gitlab.com',
      jwksURI: 'https://gitlab.com/oauth/discovery/keys',
      subjectPattern: 'project_path:group/sub/project:ref_type:branch:ref:main',
      providerName: 'GitLab CI (gitlab.com)',
    })
    expect(
      presetTarget(
        'kubernetes',
        values({
          kubernetesIssuer: 'https://oidc.example.com/id/abc',
          kubernetesJwksURI: 'https://oidc.example.com/id/abc/keys',
          kubernetesNamespace: 'prod',
          kubernetesServiceAccount: 'agent',
        }),
        undefined,
      ),
    ).toMatchObject({
      issuer: 'https://oidc.example.com/id/abc',
      trustDomain: 'oidc.example.com',
      subjectPattern: 'system:serviceaccount:prod:agent',
    })
  })

  //spec:covers REQ-IDMANAGEMENT-118: 連携先は oidc では発行者の完全一致、spiffe ではトラストドメインで探し、無効か種別が異なれば使わない。
  it('resolves the provider of the same issuer', () => {
    const gitlab = presetTarget(
      'gitlab',
      values({ gitlabProjectPath: 'g/p', gitlabBranch: 'main' }),
      undefined,
    )!
    expect(resolveTrustBundle(gitlab, [])).toEqual({ kind: 'create' })
    expect(resolveTrustBundle(gitlab, [bundle({ issuer: 'https://gitlab.com/' })])).toEqual({
      kind: 'create',
    })
    const enabled = bundle({})
    expect(resolveTrustBundle(gitlab, [enabled])).toEqual({ kind: 'existing', bundle: enabled })
    const disabled = bundle({ status: 'disabled' })
    expect(resolveTrustBundle(gitlab, [disabled])).toEqual({
      kind: 'unusable',
      bundle: disabled,
      reason: 'disabled',
    })
    const spiffe = bundle({ profile: 'spiffe' })
    expect(resolveTrustBundle(gitlab, [spiffe])).toEqual({
      kind: 'unusable',
      bundle: spiffe,
      reason: 'profile',
    })

    const spiffeTarget = presetTarget(
      'spiffe',
      values({ spiffeID: 'spiffe://example.org/agent' }),
      'example.org',
    )!
    // oidc の信頼設定のトラストドメインは運用者のラベルなので、SPIFFE の照合に使わない。
    expect(resolveTrustBundle(spiffeTarget, [bundle({ trust_domain: 'example.org' })])).toEqual({
      kind: 'create',
    })
    const spire = bundle({ profile: 'spiffe', trust_domain: 'Example.org', issuer: undefined })
    expect(resolveTrustBundle(spiffeTarget, [spire])).toEqual({ kind: 'existing', bundle: spire })
  })

  //spec:covers REQ-IDMANAGEMENT-118: 例は aud をテナントの発行者識別子にしてトークンを得て、client_credentials で要求する。
  it('writes examples that request a token with the tenant issuer as audience', () => {
    const gitlab = presetExample('gitlab', values({ gitlabBranch: 'main' }), context)
    expect(gitlab).toContain('aud: "https://idp.example/realms/acme"')
    expect(gitlab).toContain('$CI_COMMIT_BRANCH == "main"')
    expect(gitlab).toContain('-d grant_type=client_credentials')
    expect(gitlab).toContain(
      '-d client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer',
    )
    expect(gitlab).toContain("--data-urlencode 'resource=https://docs.example/mcp'")
    expect(gitlab).toContain('--data-urlencode "client_assertion=$IDMAGIC_ID_TOKEN"')

    const kubernetes = presetExample(
      'kubernetes',
      values({ kubernetesServiceAccount: 'agent' }),
      context,
    )
    expect(kubernetes).toContain('audience: "https://idp.example/realms/acme"')
    // 投影するトークンの期限は、検証する連携先の最大有効期間を超えない。
    expect(kubernetes).toContain('expirationSeconds: 900')

    const github = presetExample('github', values({ githubBranch: 'main' }), {
      ...context,
      clientID: "o'brien",
    })
    expect(github).toContain('audience=https%3A%2F%2Fidp.example%2Frealms%2Facme')
    expect(github).toContain(`--data-urlencode 'client_id=o'\\''brien'`)
  })
})
