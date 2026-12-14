import { expect, test } from 'bun:test'
import { resolve } from 'node:path'

const root = resolve(import.meta.dir, '../../..')
const registry = 'asia-northeast1-docker.pkg.dev/validation/idmagic'
const backend = `${registry}/idmagic@sha256:${'1'.repeat(64)}`
const frontend = `${registry}/idmagic-frontend@sha256:${'2'.repeat(64)}`
const schema = `${registry}/schema@sha256:${'3'.repeat(64)}`

function command(phase: string, backendImage = backend) {
  return Bun.spawnSync(
    [
      process.execPath,
      'tools/generate-infra/src/render-gke.ts',
      phase,
      'tools/generate-infra/testdata/gke-overlay-inputs.json',
      backendImage,
      frontend,
      schema,
    ],
    { cwd: root },
  )
}

type Resource = {
  kind: string
  metadata: { name: string; namespace?: string }
  spec?: Record<string, unknown>
}

function releaseResources(phase: string): Resource[] {
  const result = command(phase)
  if (!result.success) throw new Error(result.stderr.toString())
  return result.stdout
    .toString()
    .trim()
    .split('\n---\n')
    .map((entry) => JSON.parse(entry) as Resource)
}

test('スキーマ適用を先行させても、公開経路と workload は後から適用できる', () => {
  const foundation = releaseResources('foundation')
  const schemaResources = releaseResources('schema')
  const workloads = releaseResources('workloads')
  expect(schemaResources).toHaveLength(1)
  expect(schemaResources[0]?.metadata.name).toBe('idmagic-schema-3333333333333333')
  expect(JSON.stringify(schemaResources)).toContain(schema)
  expect(JSON.stringify(schemaResources)).toContain('10.187.16.12')
  expect(workloads.map((resource) => resource.kind)).toContain('Ingress')
  expect(workloads.map((resource) => resource.kind)).not.toContain('Job')
  expect(workloads.map((resource) => resource.kind)).not.toContain('SecretSync')
  expect(foundation.map((resource) => resource.kind)).not.toContain('Ingress')
  const resourceIDs = [...foundation, ...schemaResources, ...workloads].map(
    (resource) => `${resource.kind}/${resource.metadata.name}`,
  )
  expect(new Set(resourceIDs).size).toBe(releaseResources('all').length)
})

test('GKE 固有の受信範囲と Secret Manager の参照が環境別の描画に含まれる', () => {
  const resources = releaseResources('all')
  const resource = (kind: string, name: string) =>
    resources.find((entry) => entry.kind === kind && entry.metadata.name === name)
  const ingress = resource('Ingress', 'idmagic-gke')
  expect(ingress?.spec).toEqual({
    rules: [
      {
        host: 'validation.example.org',
        http: {
          paths: [
            {
              path: '/',
              pathType: 'Prefix',
              backend: { service: { name: 'idmagic-frontend', port: { name: 'http' } } },
            },
          ],
        },
      },
    ],
  })
  expect(resource('SecretSync', 'idmagic-runtime-secrets')?.spec?.serviceAccountName).toBe(
    'idmagic-runtime-sync',
  )
  expect(resource('SecretSync', 'idmagic-schema-secret')?.spec?.serviceAccountName).toBe(
    'idmagic-schema-sync',
  )
  expect(resource('SecretProviderClass', 'idmagic-data-master-keyset')?.spec?.parameters).toEqual({
    secrets:
      '- resourceName: "projects/idmagic-secrets-testing/secrets/keyset/versions/2"\n  path: "keyset.json"\n',
  })
  expect(resource('NetworkPolicy', 'idmagic-api')?.spec?.egress).toContainEqual({
    to: [{ ipBlock: { cidr: '10.187.16.12/32' } }],
    ports: [{ protocol: 'TCP', port: 5432 }],
  })
  expect(resource('BackendConfig', 'idmagic-gke')?.spec?.cdn).toMatchObject({
    enabled: true,
    cacheMode: 'USE_ORIGIN_HEADERS',
    cachePolicy: { includeHost: true },
  })
  expect(resource('FrontendConfig', 'idmagic-gke')?.spec?.redirectToHttps).toMatchObject({
    enabled: true,
  })
  expect(resource('ManagedCertificate', 'idmagic-gke')?.spec?.domains).toEqual([
    'validation.example.org',
  ])
  expect(resource('PodMonitoring', 'idmagic-gke')?.spec?.endpoints).toMatchObject([
    { port: 8080, path: '/metrics' },
  ])
  const rendered = JSON.stringify(resources)
  expect(rendered).toContain(backend)
  expect(rendered).toContain(frontend)
  expect(rendered).not.toContain('PROJECT_ID')
})

test('イメージタグだけの入力を拒み、適用できる出力を返さない', () => {
  const result = command('all', `${registry}/idmagic:latest`)
  expect(result.exitCode).not.toBe(0)
  expect(result.stdout.toString()).toBe('')
})
