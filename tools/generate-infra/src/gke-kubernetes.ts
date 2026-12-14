import { deployment, gke } from '../../../infra/parameters.ts'
import { generated, runtimeEnvironment } from './cloud.ts'
import { edgeName, namespace, runtimeSync, schemaSync } from './gke-cloud.ts'

export const overlayPath = 'infra/k8s/overlays/gke'
const placeholderRegistry = `${deployment.region}-docker.pkg.dev/PROJECT_ID/${deployment.images.repository}`
export const imagePlaceholder = {
  backend: `${placeholderRegistry}/${deployment.images.backend}@sha256:${'0'.repeat(64)}`,
  frontend: `${placeholderRegistry}/${deployment.images.frontend}@sha256:${'0'.repeat(64)}`,
  schema: `${placeholderRegistry}/schema@sha256:${'0'.repeat(64)}`,
}
export const inputPlaceholder = {
  public_host: 'idmagic.example.invalid',
  database_ip: '192.0.2.28',
  ddl_user: 'IDMAGIC_DDL_USER',
  runtime_database_secret: 'IDMAGIC_GKE_DATABASE_SECRET',
  keyset_secret: 'IDMAGIC_GKE_KEYSET_SECRET',
  ddl_secret: 'IDMAGIC_GKE_DDL_SECRET',
}
export const schemaJobPlaceholder = 'idmagic-schema-release'

const labels = { name: 'app.kubernetes.io/name', component: 'app.kubernetes.io/component' }
const frontend = 'idmagic-frontend'
const api = 'idmagic-api'
const runtimeConfig = 'idmagic-runtime'
const runtimeSecret = 'idmagic-runtime-secrets'
const keysetSecret = 'idmagic-data-master-keyset'
const schemaSecret = 'idmagic-schema-secret'
const applicationPort = deployment.ports.application
const databasePort = deployment.postgres.port

function documents(items: object[]) {
  return `# ${generated}\n${items.map((item) => Bun.YAML.stringify(item, null, 2).trimEnd()).join('\n---\n')}\n`
}

function resource(apiVersion: string, kind: string, name: string, body: object = {}) {
  return { apiVersion, kind, metadata: { name }, ...body }
}

function podLabels(component: string) {
  return { [labels.name]: deployment.name, [labels.component]: component }
}

function secretPair(name: string, serviceAccountName: string, source: string, key: string) {
  return [
    resource('secrets-store.csi.x-k8s.io/v1', 'SecretProviderClass', name, {
      spec: {
        provider: 'gke',
        parameters: { secrets: `- resourceName: "${source}"\n  path: "${key}"\n` },
      },
    }),
    resource('secret-sync.gke.io/v1', 'SecretSync', name, {
      spec: {
        serviceAccountName,
        secretProviderClassName: name,
        secretObject: { type: 'Opaque', data: [{ sourcePath: key, targetKey: key }] },
      },
    }),
  ]
}

function edge() {
  return [
    resource('networking.k8s.io/v1', 'Ingress', edgeName, {
      metadata: {
        name: edgeName,
        annotations: {
          'kubernetes.io/ingress.class': 'gce',
          'kubernetes.io/ingress.global-static-ip-name': edgeName,
          'networking.gke.io/managed-certificates': edgeName,
          'networking.gke.io/v1beta1.FrontendConfig': edgeName,
        },
      },
      spec: {
        rules: [
          {
            host: inputPlaceholder.public_host,
            http: {
              paths: [
                {
                  path: '/',
                  pathType: 'Prefix',
                  backend: { service: { name: frontend, port: { name: 'http' } } },
                },
              ],
            },
          },
        ],
      },
    }),
    resource('networking.gke.io/v1', 'ManagedCertificate', edgeName, {
      spec: { domains: [inputPlaceholder.public_host] },
    }),
    resource('networking.gke.io/v1beta1', 'FrontendConfig', edgeName, {
      spec: {
        sslPolicy: edgeName,
        redirectToHttps: { enabled: true, responseCodeName: 'PERMANENT_REDIRECT' },
      },
    }),
    resource('cloud.google.com/v1', 'BackendConfig', edgeName, {
      spec: {
        securityPolicy: { name: edgeName },
        cdn: {
          enabled: true,
          cacheMode: 'USE_ORIGIN_HEADERS',
          cachePolicy: { includeHost: true, includeProtocol: true, includeQueryString: true },
        },
        logging: { enable: true, sampleRate: 1 },
        connectionDraining: { drainingTimeoutSec: 15 },
        healthCheck: { type: 'HTTP', port: applicationPort, requestPath: '/' },
      },
    }),
  ]
}

const port = (value: number, protocol = 'TCP') => ({ protocol, port: value })
const cidr = (value: string) => ({ ipBlock: { cidr: value } })
const peer = (component: string) => ({ podSelector: { matchLabels: podLabels(component) } })
const databaseEgress = {
  to: [cidr(`${inputPlaceholder.database_ip}/32`)],
  ports: [port(databasePort)],
}
const dnsEgress = { to: [{ namespaceSelector: {} }], ports: [port(53, 'UDP'), port(53)] }
const identityEgress = {
  to: [cidr(gke.metadataRange)],
  ports: gke.metadataPorts.map((value) => port(value)),
}
const metricsCollector = {
  namespaceSelector: { matchLabels: { 'kubernetes.io/metadata.name': 'gmp-system' } },
}
const metricsIngress = { from: [metricsCollector], ports: [port(applicationPort)] }

function networkPolicies() {
  return [
    resource('networking.k8s.io/v1', 'NetworkPolicy', frontend, {
      spec: {
        podSelector: { matchLabels: podLabels('frontend') },
        policyTypes: ['Ingress', 'Egress'],
        ingress: [{ from: gke.healthCheckRanges.map(cidr), ports: [port(applicationPort)] }],
        egress: [dnsEgress, { to: [peer('api')], ports: [port(applicationPort)] }],
      },
    }),
    resource('networking.k8s.io/v1', 'NetworkPolicy', `${gke.name}-maintenance`, {
      spec: {
        podSelector: { matchLabels: podLabels('maintenance') },
        policyTypes: ['Ingress', 'Egress'],
        ingress: [],
        egress: [dnsEgress, databaseEgress],
      },
    }),
  ]
}

const lanes = ['worker-latency-sensitive', 'worker-default', 'worker-bulk']

function podMonitoring() {
  return resource('monitoring.googleapis.com/v1', 'PodMonitoring', gke.name, {
    spec: {
      selector: {
        matchLabels: { [labels.name]: deployment.name },
        matchExpressions: [{ key: labels.component, operator: 'In', values: ['api', ...lanes] }],
      },
      endpoints: [{ port: applicationPort, path: '/metrics', interval: '30s' }],
    },
  })
}

function schemaJob() {
  return resource('batch/v1', 'Job', schemaJobPlaceholder, {
    spec: {
      backoffLimit: 0,
      activeDeadlineSeconds: 1800,
      template: {
        metadata: { labels: podLabels('maintenance') },
        spec: {
          restartPolicy: 'Never',
          automountServiceAccountToken: false,
          securityContext: {
            runAsNonRoot: true,
            runAsUser: 65532,
            seccompProfile: { type: 'RuntimeDefault' },
          },
          containers: [
            {
              name: 'schema',
              image: imagePlaceholder.schema,
              args: [
                '-U',
                inputPlaceholder.ddl_user,
                '-h',
                inputPlaceholder.database_ip,
                '-p',
                String(databasePort),
                deployment.postgres.database,
                '--apply',
                '--file',
                '/schema/postgres.sql',
              ],
              env: [
                { name: 'PGSSLMODE', value: 'require' },
                {
                  name: 'PGPASSWORD',
                  valueFrom: { secretKeyRef: { name: schemaSecret, key: 'PGPASSWORD' } },
                },
              ],
              securityContext: {
                allowPrivilegeEscalation: false,
                readOnlyRootFilesystem: true,
                capabilities: { drop: ['ALL'] },
              },
            },
          ],
        },
      },
    },
  })
}

function reference(name: string) {
  return [{ configMapRef: { name: runtimeConfig } }, { secretRef: { name } }]
}

function kustomization() {
  return resource('kustomize.config.k8s.io/v1beta1', 'Kustomization', gke.name, {
    namespace,
    resources: ['../prod', 'resources.yaml'],
    patches: [
      {
        target: { kind: 'Service', name: 'idmagic-(api|frontend|worker-.*)' },
        patch: JSON.stringify([
          { op: 'replace', path: '/spec/ports/0/port', value: applicationPort },
        ]),
      },
      {
        target: { kind: 'Service', name: frontend },
        patch: JSON.stringify([
          {
            op: 'add',
            path: '/metadata/annotations',
            value: {
              'cloud.google.com/neg': JSON.stringify({ ingress: true }),
              'cloud.google.com/backend-config': JSON.stringify({ default: edgeName }),
            },
          },
        ]),
      },
      {
        target: { kind: 'ConfigMap', name: runtimeConfig },
        patch: JSON.stringify([
          {
            op: 'add',
            path: '/data',
            value: {
              ...runtimeEnvironment,
              ADDR: `:${applicationPort}`,
              SITE_ADDRESS: `:${applicationPort}`,
              BACKEND_ADDRESS: `http://${api}:${applicationPort}`,
              DATA_MASTER_KEYSET_FILE: '/etc/idmagic/data-master-keyset/keyset.json',
              DB_MAX_CONNS: '5',
              OBSERVABILITY: 'noop',
              ISSUER: `https://${inputPlaceholder.public_host}`,
              WEBAUTHN_RP_ID: inputPlaceholder.public_host,
              WEBAUTHN_RP_ORIGINS: `https://${inputPlaceholder.public_host}`,
            },
          },
        ]),
      },
      {
        target: { kind: 'Deployment', name: 'idmagic-(api|frontend|worker-.*)' },
        patch: JSON.stringify([
          { op: 'add', path: '/spec/template/spec/automountServiceAccountToken', value: false },
          {
            op: 'replace',
            path: '/spec/template/spec/containers/0/ports/0/containerPort',
            value: applicationPort,
          },
        ]),
      },
      {
        target: { kind: 'Deployment', name: frontend },
        patch: JSON.stringify([
          {
            op: 'replace',
            path: '/spec/template/spec/containers/0/image',
            value: imagePlaceholder.frontend,
          },
        ]),
      },
      {
        target: { kind: 'Deployment', name: 'idmagic-(api|worker-.*)' },
        patch: JSON.stringify([
          {
            op: 'replace',
            path: '/spec/template/spec/containers/0/image',
            value: imagePlaceholder.backend,
          },
          {
            op: 'replace',
            path: '/spec/template/spec/containers/0/envFrom',
            value: reference(runtimeSecret),
          },
        ]),
      },
      {
        target: { kind: 'Deployment', name: 'idmagic-worker-.*' },
        patch: JSON.stringify([
          {
            op: 'replace',
            path: '/spec/template/spec/containers/0/command',
            value: [deployment.commands.worker],
          },
        ]),
      },
      {
        target: { kind: 'CronJob' },
        patch: JSON.stringify([
          {
            op: 'add',
            path: '/spec/jobTemplate/spec/template/metadata',
            value: { labels: podLabels('maintenance') },
          },
          {
            op: 'add',
            path: '/spec/jobTemplate/spec/template/spec/automountServiceAccountToken',
            value: false,
          },
          {
            op: 'replace',
            path: '/spec/jobTemplate/spec/template/spec/containers/0/image',
            value: imagePlaceholder.backend,
          },
        ]),
      },
      {
        target: { kind: 'NetworkPolicy', name: 'idmagic-(api|worker-.*)' },
        patch: JSON.stringify([
          {
            op: 'replace',
            path: '/spec/egress',
            value: [dnsEgress, databaseEgress, identityEgress],
          },
        ]),
      },
      {
        target: { kind: 'NetworkPolicy', name: api },
        patch: JSON.stringify([
          {
            op: 'replace',
            path: '/spec/ingress',
            value: [{ from: [peer('frontend')], ports: [port(applicationPort)] }, metricsIngress],
          },
        ]),
      },
      {
        target: { kind: 'NetworkPolicy', name: 'idmagic-worker-.*' },
        patch: JSON.stringify([{ op: 'replace', path: '/spec/ingress', value: [metricsIngress] }]),
      },
    ],
  })
}

function batchCronJobs() {
  return Object.values(deployment.batch).map((batch) =>
    resource('batch/v1', 'CronJob', `${deployment.name}-${batch.name}`, {
      spec: {
        schedule: batch.schedule,
        concurrencyPolicy: 'Forbid',
        startingDeadlineSeconds: batch.name === deployment.batch.retention.name ? 1800 : 21600,
        successfulJobsHistoryLimit: 3,
        failedJobsHistoryLimit: 3,
        jobTemplate: {
          spec: {
            backoffLimit: 3,
            activeDeadlineSeconds: batch.timeout,
            template: {
              spec: {
                serviceAccountName: deployment.name,
                restartPolicy: 'Never',
                containers: [
                  {
                    name: 'batch',
                    image: `${placeholderRegistry}/${deployment.images.backend}:latest`,
                    command: [deployment.commands.batch, ...batch.args],
                    envFrom: reference(runtimeSecret),
                  },
                ],
              },
            },
          },
        },
      },
    }),
  )
}

export function gkeKubernetesFiles(): Record<string, string> {
  return {
    'infra/k8s/base/batch-cronjobs.yaml': documents(batchCronJobs()),
    [`${overlayPath}/kustomization.yaml`]: documents([kustomization()]),
    [`${overlayPath}/resources.yaml`]: documents([
      resource('v1', 'Namespace', namespace),
      resource('v1', 'ServiceAccount', runtimeSync, { automountServiceAccountToken: false }),
      resource('v1', 'ServiceAccount', schemaSync, { automountServiceAccountToken: false }),
      ...secretPair(
        runtimeSecret,
        runtimeSync,
        inputPlaceholder.runtime_database_secret,
        'DATABASE_URL',
      ),
      ...secretPair(keysetSecret, runtimeSync, inputPlaceholder.keyset_secret, 'keyset.json'),
      ...secretPair(schemaSecret, schemaSync, inputPlaceholder.ddl_secret, 'PGPASSWORD'),
      ...edge(),
      ...networkPolicies(),
      podMonitoring(),
      schemaJob(),
    ]),
  }
}
