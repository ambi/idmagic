export const deployment = {
  name: 'idmagic',
  region: 'asia-northeast1',
  postgres: { major: 18, port: 5432, database: 'idmagic' },
  ports: { http: 80, https: 443, application: 8080 },
  images: { repository: 'idmagic', backend: 'idmagic', frontend: 'idmagic-frontend' },
  commands: {
    api: '/app/idmagic',
    worker: '/app/idmagic-worker',
    batch: '/app/idmagic-batch',
    seed: '/app/idmagic-seed',
  },
  runtime: { persistence: 'postgres', signingKeys: 'local', dataKeys: 'static' },
  schemaBaseImage: 'sqldef/psqldef:3.11.32@sha256:c717b8239df46c18c1bd25029ebdf4059b0a86375f279fceb6566581cf3762ff',
  batch: {
    retention: { name: 'retention-sweep', schedule: '15 * * * *', timeout: 1800, args: ['retention-sweep'] },
    signingKeys: { name: 'signing-key-lifecycle', schedule: '0 0 * * *', timeout: 3600, args: ['signing-key-lifecycle', '--cadence-days=90', '--grace-days=7'] },
    dataKeys: { name: 'data-key-lifecycle', schedule: '30 0 * * *', timeout: 3600, args: ['data-key-lifecycle', '--cadence-days=90'] },
  },
} as const

export const singleHost = {
  name: 'idmagic-single-host',
  zone: 'asia-northeast1-b',
  apiPort: 8081,
  databaseUser: 'idmagic',
  frontendAddress: '172.30.185.10',
  composeSubnet: '172.30.185.0/24',
  vpcSubnet: '10.185.0.0/24',
  machineType: 'e2-small',
  bootDisk: { type: 'pd-balanced', size: 20 },
  iap: { sourceRange: '35.235.240.0/20', port: 22 },
} as const

export const cloudRun = {
  name: 'idmagic-run',
  network: { subnet: '10.186.0.0/24', databaseRange: '10.186.16.0', databasePrefix: 24 },
  sql: { tier: 'db-f1-micro', availability: 'ZONAL', diskSize: 10 },
  apiPort: 8081,
  workerInstances: 1,
  webMaxInstances: 5,
} as const

export const gke = {
  name: 'idmagic-gke',
  network: { subnet: '10.187.0.0/24', databaseRange: '10.187.16.0', databasePrefix: 24 },
  podRange: '10.188.0.0/16',
  serviceRange: '10.189.0.0/20',
  sql: { tier: 'db-custom-2-8192', availability: 'REGIONAL', diskSize: 100 },
  healthCheckRanges: ['130.211.0.0/22', '35.191.0.0/16'],
  metadataRange: '169.254.169.254/32',
  metadataPorts: [80, 8080],
} as const
