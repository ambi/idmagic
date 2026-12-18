import type { WorkloadTrustBundleRegisterInput } from '../../api'
import type { WorkloadTrustBundle, WorkloadTrustBundleProfile } from '../../types'

// WorkloadPreset はエージェントの登録で選べる発行元のプリセットである (REQ-IDMANAGEMENT-118)。
// プリセットは入力のデフォルト値と主体の組み立てだけを持ち、信頼設定と関連付けの型と検証は変えない。
export type WorkloadPreset = 'github' | 'gitlab' | 'kubernetes' | 'spiffe'

export type GitHubCondition = 'branch' | 'environment'

// PresetValues はプリセットの入力欄の値である。選んでいないプリセットの欄は使わない。
export type PresetValues = {
  githubOwner: string
  githubOwnerID: string
  githubRepository: string
  githubRepositoryID: string
  githubCondition: GitHubCondition
  githubBranch: string
  githubEnvironment: string
  gitlabIssuer: string
  gitlabJwksURI: string
  gitlabProjectPath: string
  gitlabBranch: string
  kubernetesIssuer: string
  kubernetesJwksURI: string
  kubernetesNamespace: string
  kubernetesServiceAccount: string
  spiffeID: string
  spiffeJwksURI: string
}

export const GITHUB_ISSUER = 'https://token.actions.githubusercontent.com'
export const GITHUB_JWKS_URI = 'https://token.actions.githubusercontent.com/.well-known/jwks'
export const GITLAB_ISSUER = 'https://gitlab.com'

// gitlabJwksURI は GitLab の発行者が鍵を公開する URL である。gitlab.com の Discovery 文書の
// jwks_uri と同じ形を、自己管理の GitLab にも使う。
export function gitlabJwksURI(issuer: string): string {
  return `${issuer.trim().replace(/\/+$/, '')}/oauth/discovery/keys`
}

export const emptyPresetValues: PresetValues = {
  githubOwner: '',
  githubOwnerID: '',
  githubRepository: '',
  githubRepositoryID: '',
  githubCondition: 'branch',
  githubBranch: 'main',
  githubEnvironment: '',
  gitlabIssuer: GITLAB_ISSUER,
  gitlabJwksURI: gitlabJwksURI(GITLAB_ISSUER),
  gitlabProjectPath: '',
  gitlabBranch: 'main',
  kubernetesIssuer: '',
  kubernetesJwksURI: '',
  kubernetesNamespace: '',
  kubernetesServiceAccount: '',
  spiffeID: '',
  spiffeJwksURI: '',
}

// 新しく作る信頼設定の最大有効期間。信頼設定の登録のデフォルト値と同じにする。
export const PRESET_MAX_TTL_SECONDS = 3600

// subjectPart は主体のパターンを組み立てる一つの部分として受け付けるかを返す。ワークロードの
// 主体は完全一致にするので glob の記号を、ほかの部分の条件を書き換えないよう区切りの「:」を、
// 空白とともに拒否する。slash は、allowSlash のときだけ受け付ける。
export function subjectPart(value: string, allowSlash: boolean): boolean {
  const trimmed = value.trim()
  if (trimmed === '' || /[*?[\\:\s]/.test(trimmed)) return false
  return allowSlash || !trimmed.includes('/')
}

// positiveID は GitHub の所有者とリポジトリの数値 ID として受け付けるかを返す。
export function positiveID(value: string): boolean {
  return /^[1-9][0-9]*$/.test(value.trim())
}

// githubName は GitHub の所有者名またはリポジトリ名として受け付けるかを返す。
export function githubName(value: string): boolean {
  return /^[A-Za-z0-9._-]+$/.test(value.trim())
}

// PresetTarget は、プリセットの入力から決めた信頼設定と関連付けの値である。
export type PresetTarget = {
  profile: WorkloadTrustBundleProfile
  // issuer は oidc の発行者である。spiffe では持たない。
  issuer?: string
  // trustDomain は spiffe ではトラストドメイン、oidc では運用者のラベル（発行者のホスト名）である。
  trustDomain: string
  // jwksURI は新しく作る信頼設定の鍵の取得元である。既存の信頼設定を使うときは使わない。
  jwksURI: string
  subjectPattern: string
  // providerName は新しく作る信頼設定の名前である。
  providerName: string
}

// githubSubject は ID を含む不変の形式の GitHub Actions の主体を返す。名前だけの形式は作らない。
export function githubSubject(values: PresetValues): string {
  const repository = `repo:${values.githubOwner.trim()}@${values.githubOwnerID.trim()}/${values.githubRepository.trim()}@${values.githubRepositoryID.trim()}`
  return values.githubCondition === 'environment'
    ? `${repository}:environment:${values.githubEnvironment.trim()}`
    : `${repository}:ref:refs/heads/${values.githubBranch.trim()}`
}

function hostOf(issuer: string): string {
  try {
    return new URL(issuer).hostname
  } catch {
    return ''
  }
}

// presetTarget は検査済みの入力から信頼設定と関連付けの値を決める。入力は呼び出し元が検査する。
// spiffeTrustDomain は SPIFFE ID のトラストドメインであり、読めなければ undefined を渡す。
export function presetTarget(
  preset: WorkloadPreset,
  values: PresetValues,
  spiffeTrustDomain: string | undefined,
): PresetTarget | undefined {
  switch (preset) {
    case 'github':
      return {
        profile: 'oidc',
        issuer: GITHUB_ISSUER,
        trustDomain: hostOf(GITHUB_ISSUER),
        jwksURI: GITHUB_JWKS_URI,
        subjectPattern: githubSubject(values),
        providerName: `GitHub Actions (${hostOf(GITHUB_ISSUER)})`,
      }
    case 'gitlab': {
      const issuer = values.gitlabIssuer.trim()
      return {
        profile: 'oidc',
        issuer,
        trustDomain: hostOf(issuer),
        jwksURI: values.gitlabJwksURI.trim(),
        subjectPattern: `project_path:${values.gitlabProjectPath.trim()}:ref_type:branch:ref:${values.gitlabBranch.trim()}`,
        providerName: `GitLab CI (${hostOf(issuer)})`,
      }
    }
    case 'kubernetes': {
      const issuer = values.kubernetesIssuer.trim()
      return {
        profile: 'oidc',
        issuer,
        trustDomain: hostOf(issuer),
        jwksURI: values.kubernetesJwksURI.trim(),
        subjectPattern: `system:serviceaccount:${values.kubernetesNamespace.trim()}:${values.kubernetesServiceAccount.trim()}`,
        providerName: `Kubernetes (${hostOf(issuer)})`,
      }
    }
    case 'spiffe':
      if (!spiffeTrustDomain) return undefined
      return {
        profile: 'spiffe',
        trustDomain: spiffeTrustDomain,
        jwksURI: values.spiffeJwksURI.trim(),
        subjectPattern: values.spiffeID.trim(),
        providerName: `SPIFFE (${spiffeTrustDomain})`,
      }
  }
}

// TrustBundleResolution は、プリセットの発行元に対してテナントの信頼設定をどう使うかである。
export type TrustBundleResolution =
  | { kind: 'existing'; bundle: WorkloadTrustBundle }
  | { kind: 'create' }
  // unusable は、同じ発行元の信頼設定が無効か種別が異なり、作ることも使うこともできない状態である。
  | { kind: 'unusable'; bundle: WorkloadTrustBundle; reason: 'disabled' | 'profile' }

// resolveTrustBundle は同じ発行元の信頼設定を探す。oidc は発行者の完全一致（サーバーの発行者の
// 一意性と、クライアント認証の iss による選択と同じ）、spiffe は spiffe の信頼設定のトラスト
// ドメインで探す。見つけた信頼設定は有効化も変更もしない。
export function resolveTrustBundle(
  target: PresetTarget,
  bundles: WorkloadTrustBundle[],
): TrustBundleResolution {
  const found =
    target.profile === 'spiffe'
      ? bundles.find(
          (bundle) =>
            bundle.profile === 'spiffe' &&
            bundle.trust_domain.toLowerCase() === target.trustDomain.toLowerCase(),
        )
      : bundles.find((bundle) => bundle.issuer !== undefined && bundle.issuer === target.issuer)
  if (!found) return { kind: 'create' }
  if (found.profile !== target.profile)
    return { kind: 'unusable', bundle: found, reason: 'profile' }
  if (found.status !== 'enabled') return { kind: 'unusable', bundle: found, reason: 'disabled' }
  return { kind: 'existing', bundle: found }
}

// trustBundleRegistration は新しく作る信頼設定の登録の入力である。受理する audience はテナントの
// 発行者識別子だけにする。
export function trustBundleRegistration(
  target: PresetTarget,
  tenantIssuer: string,
): WorkloadTrustBundleRegisterInput {
  return {
    name: target.providerName,
    profile: target.profile,
    trust_domain: target.trustDomain,
    ...(target.issuer ? { issuer: target.issuer } : {}),
    jwks_uri: target.jwksURI,
    accepted_audiences: [tenantIssuer],
    max_subject_token_ttl_seconds: PRESET_MAX_TTL_SECONDS,
  }
}

// ExampleContext は、登録の結果から設定の例を組み立てる値である。
export type ExampleContext = {
  tenantIssuer: string
  tokenEndpoint: string
  clientID: string
  resources: string[]
  // maxTTLSeconds は検証に使う信頼設定の最大有効期間である。Kubernetes の例の期限に使う。
  maxTTLSeconds: number
}

const ASSERTION_TYPE = 'urn:ietf:params:oauth:client-assertion-type:jwt-bearer'

// tokenRequest は、ワークロードのトークンを入れた変数 assertion で client_credentials を要求する
// curl の行である。値は URL エンコードして送る。
function tokenRequest(context: ExampleContext, assertion: string): string[] {
  return [
    `ACCESS_TOKEN=$(curl -sSf ${shellQuote(context.tokenEndpoint)} \\`,
    '  -d grant_type=client_credentials \\',
    `  --data-urlencode ${shellQuote(`client_id=${context.clientID}`)} \\`,
    `  -d client_assertion_type=${ASSERTION_TYPE} \\`,
    ...context.resources.map(
      (resource) => `  --data-urlencode ${shellQuote(`resource=${resource}`)} \\`,
    ),
    `  --data-urlencode "client_assertion=${assertion}" | jq -r .access_token)`,
  ]
}

function shellQuote(value: string): string {
  return `'${value.replaceAll("'", `'\\''`)}'`
}

function yamlString(value: string): string {
  return JSON.stringify(value)
}

function indentLines(lines: string[], indent: string): string[] {
  return lines.map((line) => `${indent}${line}`)
}

// presetExample は、選んだプリセットで aud をテナントの発行者識別子にしてトークンを得て、
// client_credentials で要求する設定の例を返す。
export function presetExample(
  preset: WorkloadPreset,
  values: PresetValues,
  context: ExampleContext,
): string {
  switch (preset) {
    case 'github': {
      const audience = encodeURIComponent(context.tenantIssuer)
      return [
        'permissions:',
        '  id-token: write',
        '  contents: read',
        'jobs:',
        '  agent:',
        '    runs-on: ubuntu-latest',
        ...(values.githubCondition === 'environment'
          ? [`    environment: ${yamlString(values.githubEnvironment.trim())}`]
          : [`    if: github.ref == ${yamlString(`refs/heads/${values.githubBranch.trim()}`)}`]),
        '    steps:',
        '      - name: Get an access token',
        '        run: |',
        '          ID_TOKEN=$(curl -sSf -H "Authorization: bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" \\',
        `            "$ACTIONS_ID_TOKEN_REQUEST_URL&audience=${audience}" | jq -r .value)`,
        ...indentLines(tokenRequest(context, '$ID_TOKEN'), '          '),
        '          echo "::add-mask::$ACCESS_TOKEN"',
      ].join('\n')
    }
    case 'gitlab':
      return [
        'agent:',
        '  id_tokens:',
        '    IDMAGIC_ID_TOKEN:',
        `      aud: ${yamlString(context.tenantIssuer)}`,
        '  rules:',
        `    - if: $CI_COMMIT_BRANCH == ${yamlString(values.gitlabBranch.trim())}`,
        '  script:',
        '    - |',
        ...indentLines(tokenRequest(context, '$IDMAGIC_ID_TOKEN'), '      '),
      ].join('\n')
    case 'kubernetes':
      return [
        '# Pod spec',
        'spec:',
        `  serviceAccountName: ${yamlString(values.kubernetesServiceAccount.trim())}`,
        '  containers:',
        '    - name: agent',
        '      volumeMounts:',
        '        - name: idmagic-token',
        '          mountPath: /var/run/secrets/idmagic',
        '          readOnly: true',
        '  volumes:',
        '    - name: idmagic-token',
        '      projected:',
        '        sources:',
        '          - serviceAccountToken:',
        '              path: token',
        `              audience: ${yamlString(context.tenantIssuer)}`,
        `              expirationSeconds: ${Math.min(context.maxTTLSeconds, PRESET_MAX_TTL_SECONDS)}`,
        '',
        '# In the container',
        ...tokenRequest(context, '$(cat /var/run/secrets/idmagic/token)'),
      ].join('\n')
    case 'spiffe':
      return [
        `# Fetch a JWT-SVID for ${values.spiffeID.trim()} whose audience is ${context.tenantIssuer}, e.g.`,
        `# spire-agent api fetch jwt -audience ${shellQuote(context.tenantIssuer)}`,
        ...tokenRequest(context, '$JWT_SVID'),
      ].join('\n')
  }
}
