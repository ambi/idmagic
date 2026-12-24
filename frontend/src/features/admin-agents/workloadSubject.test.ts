import { describe, expect, it } from 'bun:test'
import type { WorkloadTrustBundle } from '../../types'
import {
  defaultSubjectFormat,
  emptySubjectValues,
  githubSubject,
  type SubjectValues,
  subjectPart,
  subjectPattern,
  tokenExample,
} from './workloadSubject'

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

const values = (patch: Partial<SubjectValues>): SubjectValues => ({
  ...emptySubjectValues,
  ...patch,
})

const context = {
  tenantIssuer: 'https://idp.example/realms/acme',
  tokenEndpoint: 'https://idp.example/realms/acme/token',
  clientID: 'client-1',
  resources: ['https://docs.example/mcp'],
  maxTTLSeconds: 900,
}

describe('workload subject', () => {
  //spec:covers REQ-IDMANAGEMENT-119: 主体の部分は glob の記号、区切りの「:」、空白を拒否し、slash は許した欄だけで受け付ける。
  it('accepts only exact subject parts', () => {
    for (const value of ['', ' ', 'a b', 'a:b', '*', 'a?', '[a]', 'a\\b'])
      expect(subjectPart(value, true)).toBe(false)
    expect(subjectPart('feature/login', true)).toBe(true)
    expect(subjectPart('feature/login', false)).toBe(false)
    expect(subjectPart(' prod ', false)).toBe(true)
  })

  //spec:covers REQ-IDMANAGEMENT-119: GitHub Actions の主体は所有者とリポジトリの ID を含み、ブランチか environment の一方で終わる。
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

  //spec:covers REQ-IDMANAGEMENT-119: GitLab CI、Kubernetes、SPIFFE、直接入力の主体を入力から決める。
  it('builds the subject of the other formats', () => {
    expect(
      subjectPattern(
        'gitlab',
        values({ gitlabProjectPath: ' group/sub/project ', gitlabBranch: 'main' }),
      ),
    ).toBe('project_path:group/sub/project:ref_type:branch:ref:main')
    expect(
      subjectPattern(
        'kubernetes',
        values({ kubernetesNamespace: 'prod', kubernetesServiceAccount: 'agent' }),
      ),
    ).toBe('system:serviceaccount:prod:agent')
    expect(subjectPattern('spiffe', values({ spiffeID: 'spiffe://example.org/agent' }))).toBe(
      'spiffe://example.org/agent',
    )
    expect(subjectPattern('custom', values({ custom: 'repo:*' }))).toBe('repo:*')
  })

  //spec:covers REQ-IDMANAGEMENT-119: 形式の初期値は連携先の種別と発行者から決め、見分けられない発行者は直接入力にする。
  it('chooses the initial format from the provider', () => {
    expect(defaultSubjectFormat(bundle({}))).toBe('gitlab')
    expect(
      defaultSubjectFormat(bundle({ issuer: 'https://token.actions.githubusercontent.com' })),
    ).toBe('github')
    expect(defaultSubjectFormat(bundle({ issuer: 'https://gitlab.example' }))).toBe('custom')
    expect(defaultSubjectFormat(bundle({ profile: 'spiffe', issuer: undefined }))).toBe('spiffe')
  })

  //spec:covers REQ-IDMANAGEMENT-119: 例は aud をテナントの発行者識別子にしてトークンを得て、client_credentials で要求する。
  it('writes examples that request a token with the tenant issuer as audience', () => {
    const gitlab = tokenExample('gitlab', values({ gitlabBranch: 'main' }), context)
    expect(gitlab).toContain('aud: "https://idp.example/realms/acme"')
    expect(gitlab).toContain('$CI_COMMIT_BRANCH == "main"')
    expect(gitlab).toContain('-d grant_type=client_credentials')
    expect(gitlab).toContain(
      '-d client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer',
    )
    expect(gitlab).toContain("--data-urlencode 'resource=https://docs.example/mcp'")
    expect(gitlab).toContain('--data-urlencode "client_assertion=$IDMAGIC_ID_TOKEN"')

    const kubernetes = tokenExample(
      'kubernetes',
      values({ kubernetesServiceAccount: 'agent' }),
      context,
    )
    expect(kubernetes).toContain('audience: "https://idp.example/realms/acme"')
    // 投影するトークンの期限は、検証する連携先の最大有効期間を超えない。
    expect(kubernetes).toContain('expirationSeconds: 900')

    const github = tokenExample('github', values({ githubBranch: 'main' }), {
      ...context,
      clientID: "o'brien",
    })
    expect(github).toContain('audience=https%3A%2F%2Fidp.example%2Frealms%2Facme')
    expect(github).toContain(`--data-urlencode 'client_id=o'\\''brien'`)
  })
})
