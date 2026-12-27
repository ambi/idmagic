import type { WorkloadTrustBundleResponse } from '../../types'

// SubjectFormat は、選んだ信頼設定の発行元に合わせた主体の組み立て方である (REQ-IDMANAGEMENT-119)。
// custom は主体のパターンをそのまま入力する。
export type SubjectFormat = 'github' | 'gitlab' | 'kubernetes' | 'spiffe' | 'custom'

// SubjectValues は形式ごとの入力欄の値である。選んでいない形式の欄は使わない。
export type SubjectValues = {
  // githubRepository は "<所有者>/<リポジトリ>" である。
  githubRepository: string
  githubOwnerID: string
  githubRepositoryID: string
  githubCondition: 'branch' | 'environment'
  githubBranch: string
  githubEnvironment: string
  gitlabProjectPath: string
  gitlabBranch: string
  kubernetesNamespace: string
  kubernetesServiceAccount: string
  spiffeID: string
  custom: string
}

export const emptySubjectValues: SubjectValues = {
  githubRepository: '',
  githubOwnerID: '',
  githubRepositoryID: '',
  githubCondition: 'branch',
  githubBranch: 'main',
  githubEnvironment: '',
  gitlabProjectPath: '',
  gitlabBranch: 'main',
  kubernetesNamespace: '',
  kubernetesServiceAccount: '',
  spiffeID: '',
  custom: '',
}

// isGitHubCom は、発行元が github.com の GitHub Actions かを返す。GitHub Enterprise Server の ID は
// GitHub の公開 API では分からない (REQ-IDMANAGEMENT-119)。
export function isGitHubCom(bundle: WorkloadTrustBundleResponse): boolean {
  return bundle.issuer === 'https://token.actions.githubusercontent.com'
}

// defaultSubjectFormat は信頼設定から形式の初期値を決める。Kubernetes の発行者はクラスターごとに
// 異なり URL から見分けられないので、管理者に選ばせる。
export function defaultSubjectFormat(bundle: WorkloadTrustBundleResponse): SubjectFormat {
  if (bundle.profile === 'spiffe') return 'spiffe'
  if (isGitHubCom(bundle)) return 'github'
  if (bundle.issuer === 'https://gitlab.com') return 'gitlab'
  return 'custom'
}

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

// githubRepository は "<所有者>/<リポジトリ>" として受け付けるかを返す。
export function githubRepository(value: string): boolean {
  return /^[A-Za-z0-9._-]+\/[A-Za-z0-9._-]+$/.test(value.trim())
}

// githubSubject は ID を含む不変の形式の GitHub Actions の主体を返す。名前だけの形式は作らない。
export function githubSubject(values: SubjectValues): string {
  const [owner, name] = values.githubRepository.trim().split('/')
  const repository = `repo:${owner}@${values.githubOwnerID.trim()}/${name}@${values.githubRepositoryID.trim()}`
  return values.githubCondition === 'environment'
    ? `${repository}:environment:${values.githubEnvironment.trim()}`
    : `${repository}:ref:refs/heads/${values.githubBranch.trim()}`
}

// subjectPattern は検査済みの入力から主体のパターンを組み立てる。入力は呼び出し元が検査する。
export function subjectPattern(format: SubjectFormat, values: SubjectValues): string {
  switch (format) {
    case 'github':
      return githubSubject(values)
    case 'gitlab':
      return `project_path:${values.gitlabProjectPath.trim()}:ref_type:branch:ref:${values.gitlabBranch.trim()}`
    case 'kubernetes':
      return `system:serviceaccount:${values.kubernetesNamespace.trim()}:${values.kubernetesServiceAccount.trim()}`
    case 'spiffe':
      return values.spiffeID.trim()
    case 'custom':
      return values.custom.trim()
  }
}

// ExampleContext は、登録の結果から設定の例を組み立てる値である。
export type ExampleContext = {
  tenantIssuer: string
  tokenEndpoint: string
  clientID: string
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

// tokenExample は、選んだ形式で aud をテナントの発行者識別子にしてトークンを得て、
// client_credentials で要求する設定の例を返す。
export function tokenExample(
  format: SubjectFormat,
  values: SubjectValues,
  context: ExampleContext,
): string {
  switch (format) {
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
        `              expirationSeconds: ${Math.min(context.maxTTLSeconds, 3600)}`,
        '',
        '# In the container',
        ...tokenRequest(context, '$(cat /var/run/secrets/idmagic/token)'),
      ].join('\n')
    case 'custom':
      return ''
    case 'spiffe':
      return [
        `# Fetch a JWT-SVID for ${values.spiffeID.trim()} whose audience is ${context.tenantIssuer}, e.g.`,
        `# spire-agent api fetch jwt -audience ${shellQuote(context.tenantIssuer)}`,
        ...tokenRequest(context, '$JWT_SVID'),
      ].join('\n')
  }
}
