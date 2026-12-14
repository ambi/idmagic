import { readFile } from 'node:fs/promises'
import { BlockList, isIP } from 'node:net'
import { gke } from '../../../infra/parameters.ts'
import { ddlRolePattern, hostnamePattern } from './cloud.ts'
import {
  imagePlaceholder,
  inputPlaceholder,
  overlayPath,
  schemaJobPlaceholder,
} from './gke-kubernetes.ts'

const phases = ['all', 'foundation', 'schema', 'workloads'] as const
type Phase = (typeof phases)[number]
type Inputs = Record<keyof typeof inputPlaceholder, string>
const foundationalKinds = new Set([
  'Namespace',
  'ServiceAccount',
  'SecretSync',
  'SecretProviderClass',
  'NetworkPolicy',
])
const secretResource = /^projects\/[a-z0-9-]+\/secrets\/[A-Za-z0-9_-]+\/versions\/[1-9][0-9]*$/
const hostname = new RegExp(hostnamePattern)
const ddlRole = new RegExp(ddlRolePattern)
const databaseIPs = new BlockList()
databaseIPs.addSubnet(gke.network.databaseRange, gke.network.databasePrefix)
const inputValidation = {
  public_host: (value: string) => value.length <= 253 && hostname.test(value),
  database_ip: (value: string) => isIP(value) === 4 && databaseIPs.check(value),
  ddl_user: (value: string) => ddlRole.test(value),
  runtime_database_secret: (value: string) => secretResource.test(value),
  keyset_secret: (value: string) => secretResource.test(value),
  ddl_secret: (value: string) => secretResource.test(value),
} satisfies Record<keyof Inputs, (value: string) => boolean>

function parseInputs(raw: string): Inputs {
  const input = JSON.parse(raw) as Partial<Record<keyof Inputs, unknown>> | null
  if (input === null || typeof input !== 'object' || Array.isArray(input)) {
    throw new Error('OpenTofu の overlay_inputs 出力を JSON オブジェクトで指定してください。')
  }
  const fields = Object.keys(inputValidation) as (keyof Inputs)[]
  const parsed = {} as Inputs
  for (const field of fields) {
    const value = input[field]
    if (typeof value !== 'string' || !inputValidation[field](value)) {
      throw new Error(`GKE のデプロイ入力が無効です。 ${field}`)
    }
    parsed[field] = value
  }
  const secrets = [parsed.runtime_database_secret, parsed.keyset_secret, parsed.ddl_secret]
  if (new Set(secrets.map((secret) => secret.split('/versions/')[0])).size !== secrets.length) {
    throw new Error(
      '接続 URL、マスター鍵セット、DDL パスワードに個別のシークレットを指定してください。',
    )
  }
  return parsed
}

function releaseImage(image: string | undefined): string {
  if (
    image === undefined ||
    !/^[a-z0-9][a-z0-9._:/-]*@sha256:[0-9a-f]{64}$/.test(image) ||
    image.endsWith('0'.repeat(64))
  ) {
    throw new Error('公開済みのイメージ参照を SHA-256 ダイジェストで指定してください。')
  }
  return image
}

type Manifest = { kind: string; metadata: { name: string } }

function render(raw: string, replacements: Map<string, string>, phase: Phase): string {
  const pattern = new RegExp(
    [...replacements.keys()].map((value) => RegExp.escape(value)).join('|'),
    'g',
  )
  const rendered: Manifest[] = raw
    .split(/^---\s*$/m)
    .filter((part) => part.trim())
    .map(
      (part) =>
        // YAML を解析した後に値を置き換え、接続情報が YAML の構文として解釈されるのを防ぐ。
        JSON.parse(JSON.stringify(Bun.YAML.parse(part)), (_key, value: unknown) =>
          typeof value === 'string'
            ? value.replaceAll(pattern, (token) => replacements.get(token) ?? token)
            : value,
        ) as Manifest,
    )
  const job = replacements.get(schemaJobPlaceholder)
  const selected = rendered.filter((resource) => {
    if (phase === 'all') return true
    const foundation = foundationalKinds.has(resource.kind)
    const schema = resource.kind === 'Job' && resource.metadata.name === job
    return { foundation, schema, workloads: !foundation && !schema }[phase]
  })
  if (selected.length === 0)
    throw new Error(`GKE の生成物に指定されたリソースがありません。 ${phase}`)
  return `${selected.map((resource) => JSON.stringify(resource, null, 2)).join('\n---\n')}\n`
}

const [, , phase, inputFile, backend, frontend, schema] = process.argv
if (!(phases as readonly unknown[]).includes(phase) || !inputFile || process.argv.length !== 7) {
  throw new Error(
    'Usage: mise run render-gke -- <all|foundation|schema|workloads> <overlay-inputs.json> <backend-image> <frontend-image> <schema-image>',
  )
}

const inputs = parseInputs(await readFile(inputFile, 'utf8'))
const schemaImage = releaseImage(schema)
const replacements = new Map<string, string>([
  ...Object.entries(inputPlaceholder).map(
    ([key, value]) => [value, inputs[key as keyof Inputs]] as const,
  ),
  [imagePlaceholder.backend, releaseImage(backend)],
  [imagePlaceholder.frontend, releaseImage(frontend)],
  [imagePlaceholder.schema, schemaImage],
  [schemaJobPlaceholder, `idmagic-schema-${schemaImage.slice(-64, -48)}`],
])
const build = Bun.spawnSync(['kustomize', 'build', overlayPath], { stderr: 'inherit' })
if (!build.success) throw new Error('GKE の Kustomize 描画が失敗しました。')
const manifests = build.stdout.toString()
for (const placeholder of replacements.keys()) {
  if (!manifests.includes(placeholder))
    throw new Error(`GKE の生成物に置換対象がありません。 ${placeholder}`)
}
process.stdout.write(render(manifests, replacements, phase as Phase))
