import { cloudRun, deployment } from '../../../infra/parameters.ts'
import {
  cloudRoot,
  cloudVariables,
  databaseIP,
  digestImage,
  endpoint,
  generated,
  networkId,
  networkName,
  project,
  runtimeEnvironment,
  secretAccess,
  subnetName,
  tofuExpression as ref,
  tofuFile,
} from './cloud.ts'

const name = cloudRun.name
const region = deployment.region
const keyMount = '/var/run/idmagic-keys'
const keyFilename = 'keyset.json'
const serviceName = ref('google_cloud_run_v2_service.web.name')
const backendImage = ref('var.backend_image')
const publicIP = ref('google_compute_global_address.edge.address')
const role = (account: string) => `serviceAccount:${ref(`google_service_account.${account}.email`)}`
const vpc = {
  egress: 'ALL_TRAFFIC',
  network_interfaces: { network: networkName, subnetwork: subnetName, tags: [name] },
}

const externalRanges = ref('var.external_https_cidrs')
const hasExternalRanges = ref('length(var.external_https_cidrs) > 0 ? 1 : 0')

function egressResources() {
  const firewall = { network: networkId, direction: 'EGRESS', target_tags: [name] }
  return {
    google_compute_firewall: {
      database: {
        ...firewall,
        name: `${name}-database`,
        priority: 1000,
        destination_ranges: [
          `${cloudRun.network.databaseRange}/${cloudRun.network.databasePrefix}`,
        ],
        allow: { protocol: 'tcp', ports: [String(deployment.postgres.port)] },
      },
      external: {
        ...firewall,
        count: hasExternalRanges,
        name: `${name}-external`,
        priority: 1000,
        destination_ranges: externalRanges,
        allow: { protocol: 'tcp', ports: [String(deployment.ports.https)] },
      },
      deny: {
        ...firewall,
        name: `${name}-deny-egress`,
        priority: 65534,
        destination_ranges: ['0.0.0.0/0'],
        deny: { protocol: 'all' },
      },
    },
    google_compute_router: {
      external: { count: hasExternalRanges, name, network: networkId, region },
    },
    google_compute_router_nat: {
      external: {
        count: hasExternalRanges,
        name,
        region,
        router: ref('google_compute_router.external[0].name'),
        nat_ip_allocate_option: 'AUTO_ONLY',
        source_subnetwork_ip_ranges_to_nat: 'LIST_OF_SUBNETWORKS',
        subnetwork: {
          name: ref('google_compute_subnetwork.main.id'),
          source_ip_ranges_to_nat: ['ALL_IP_RANGES'],
        },
      },
    },
  }
}

function secret(source: string) {
  return `projects/${ref('var.secret_project_id')}/secrets/${ref(`var.${source}.name`)}`
}

function secretEnv(name: string, source: string) {
  return {
    name,
    value_source: {
      secret_key_ref: { secret: secret(source), version: ref(`var.${source}.version`) },
    },
  }
}

function env(values: Record<string, string>) {
  return Object.entries(values).map(([name, value]) => ({ name, value }))
}

const runtimeEnv = [
  ...env({
    ...runtimeEnvironment,
    DATA_MASTER_KEYSET_FILE: `${keyMount}/${keyFilename}`,
    DB_MAX_CONNS: '5',
  }),
  secretEnv('DATABASE_URL', 'runtime_database_secret'),
]
const keyVolume = {
  name: 'data-keyset',
  secret: {
    secret: secret('keyset_secret'),
    items: { version: ref('var.keyset_secret.version'), path: keyFilename },
  },
}
const keyVolumeMount = { name: keyVolume.name, mount_path: keyMount }

function runJob(account: string, container: object, timeout: number, runtimeKeys: boolean) {
  return {
    name: `${name}-${account}`,
    location: region,
    template: {
      parallelism: 1,
      task_count: 1,
      template: {
        service_account: ref(`google_service_account.${runtimeKeys ? 'batch' : 'schema'}.email`),
        timeout: `${timeout}s`,
        max_retries: 0,
        vpc_access: vpc,
        containers: container,
        ...(runtimeKeys && { volumes: keyVolume }),
      },
    },
    depends_on: runtimeKeys
      ? [
          'google_secret_manager_secret_iam_member.batch_database',
          'google_secret_manager_secret_iam_member.batch_keyset',
        ]
      : ['google_secret_manager_secret_iam_member.schema_password', 'google_sql_database.main'],
  }
}

function edgeResources() {
  return {
    google_compute_global_address: {
      edge: { name, depends_on: ['google_project_service.enabled'] },
    },
    google_compute_region_network_endpoint_group: {
      web: {
        name,
        region,
        network_endpoint_type: 'SERVERLESS',
        cloud_run: { service: serviceName },
      },
    },
    google_compute_backend_service: {
      web: {
        name,
        protocol: 'HTTP',
        load_balancing_scheme: 'EXTERNAL_MANAGED',
        backend: { group: ref('google_compute_region_network_endpoint_group.web.id') },
      },
    },
    google_compute_managed_ssl_certificate: { web: { name, managed: { domains: [endpoint] } } },
    google_compute_ssl_policy: { web: { name, profile: 'MODERN', min_tls_version: 'TLS_1_2' } },
    google_compute_url_map: {
      https: { name, default_service: ref('google_compute_backend_service.web.id') },
      http: {
        name: `${name}-redirect`,
        default_url_redirect: {
          host_redirect: endpoint,
          https_redirect: true,
          strip_query: false,
          redirect_response_code: 'PERMANENT_REDIRECT',
        },
      },
    },
    google_compute_target_https_proxy: {
      web: {
        name,
        url_map: ref('google_compute_url_map.https.id'),
        ssl_certificates: [ref('google_compute_managed_ssl_certificate.web.id')],
        ssl_policy: ref('google_compute_ssl_policy.web.id'),
      },
    },
    google_compute_target_http_proxy: {
      redirect: { name: `${name}-redirect`, url_map: ref('google_compute_url_map.http.id') },
    },
    google_compute_global_forwarding_rule: {
      https: {
        name,
        ip_address: publicIP,
        port_range: String(deployment.ports.https),
        load_balancing_scheme: 'EXTERNAL_MANAGED',
        target: ref('google_compute_target_https_proxy.web.id'),
      },
      http: {
        name: `${name}-redirect`,
        ip_address: publicIP,
        port_range: String(deployment.ports.http),
        load_balancing_scheme: 'EXTERNAL_MANAGED',
        target: ref('google_compute_target_http_proxy.redirect.id'),
      },
    },
  }
}

export function cloudRunFiles(): Record<string, string> {
  const root = cloudRoot(cloudRun, ['run.googleapis.com', 'cloudscheduler.googleapis.com'])
  const edge = edgeResources()
  const batches = Object.values(deployment.batch)
  const serviceAccounts = ['web', 'worker', 'batch', 'schema', 'scheduler']
  return {
    'infra/deploy/cloud-run/main.tf.json': tofuFile({
      ...root,
      variable: {
        ...cloudVariables(),
        external_https_cidrs: {
          type: 'list(string)',
          default: [],
          description: '外部連携先として許可する IPv4 の範囲。',
          validation: {
            condition: ref(
              'alltrue([for range in var.external_https_cidrs : can(cidrnetmask(range)) && try(tonumber(split("/", range)[1]) > 0, false)])',
            ),
            error_message: 'Supply explicit IPv4 CIDRs for external HTTPS destinations.',
          },
        },
        backend_image: digestImage('backend_image', 'バックエンドのリリースイメージ。'),
        frontend_image: digestImage('frontend_image', 'フロントエンドのリリースイメージ。'),
        schema_image: digestImage(
          'schema_image',
          '同じリリースの PostgreSQL スキーマを含むイメージ。',
        ),
      },
      resource: {
        ...root.resource,
        ...edge,
        ...egressResources(),
        google_compute_global_address: {
          ...root.resource.google_compute_global_address,
          ...edge.google_compute_global_address,
        },
        google_compute_subnetwork: {
          main: {
            name,
            region,
            network: networkId,
            ip_cidr_range: cloudRun.network.subnet,
            private_ip_google_access: true,
          },
        },
        google_service_account: Object.fromEntries(
          serviceAccounts.map((account) => [
            account,
            { account_id: `${name}-${account}`, depends_on: ['google_project_service.enabled'] },
          ]),
        ),
        google_secret_manager_secret_iam_member: {
          web_database: secretAccess('runtime_database_secret', role('web')),
          web_keyset: secretAccess('keyset_secret', role('web')),
          worker_database: secretAccess('runtime_database_secret', role('worker')),
          worker_keyset: secretAccess('keyset_secret', role('worker')),
          batch_database: secretAccess('runtime_database_secret', role('batch')),
          batch_keyset: secretAccess('keyset_secret', role('batch')),
          schema_password: secretAccess('ddl_secret', role('schema')),
        },
        google_cloud_run_v2_service: {
          web: {
            name,
            location: region,
            ingress: 'INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER',
            default_uri_disabled: true,
            invoker_iam_disabled: true,
            template: {
              service_account: ref('google_service_account.web.email'),
              scaling: { max_instance_count: cloudRun.webMaxInstances },
              vpc_access: vpc,
              volumes: keyVolume,
              containers: [
                {
                  name: 'frontend',
                  image: ref('var.frontend_image'),
                  ports: { container_port: deployment.ports.application },
                  depends_on: ['api'],
                  env: env({
                    SITE_ADDRESS: `:${deployment.ports.application}`,
                    BACKEND_ADDRESS: `http://127.0.0.1:${cloudRun.apiPort}`,
                  }),
                  resources: { limits: { cpu: '1', memory: '256Mi' }, cpu_idle: true },
                },
                {
                  name: 'api',
                  image: backendImage,
                  command: [deployment.commands.api],
                  startup_probe: {
                    period_seconds: 5,
                    timeout_seconds: 3,
                    failure_threshold: 36,
                    http_get: { path: '/startupz', port: cloudRun.apiPort },
                  },
                  env: [
                    ...runtimeEnv,
                    ...env({
                      ADDR: `:${cloudRun.apiPort}`,
                      ISSUER: `https://${endpoint}`,
                      WEBAUTHN_RP_ID: endpoint,
                      WEBAUTHN_RP_ORIGINS: `https://${endpoint}`,
                      TRUSTED_PROXY_CIDRS: '127.0.0.1/32',
                    }),
                  ],
                  volume_mounts: keyVolumeMount,
                  resources: { limits: { cpu: '1', memory: '512Mi' }, cpu_idle: true },
                },
              ],
            },
            depends_on: [
              'google_secret_manager_secret_iam_member.web_database',
              'google_secret_manager_secret_iam_member.web_keyset',
              'google_compute_firewall.database',
              'google_compute_firewall.deny',
            ],
          },
        },
        google_cloud_run_v2_worker_pool: {
          main: {
            name: `${name}-worker`,
            location: region,
            scaling: { scaling_mode: 'MANUAL', manual_instance_count: cloudRun.workerInstances },
            template: {
              service_account: ref('google_service_account.worker.email'),
              vpc_access: vpc,
              volumes: keyVolume,
              containers: {
                image: backendImage,
                command: [deployment.commands.worker],
                env: runtimeEnv,
                resources: { limits: { cpu: '1', memory: '512Mi' } },
                volume_mounts: keyVolumeMount,
              },
            },
            depends_on: [
              'google_secret_manager_secret_iam_member.worker_database',
              'google_secret_manager_secret_iam_member.worker_keyset',
              'google_compute_firewall.database',
              'google_compute_firewall.deny',
            ],
          },
        },
        google_cloud_run_v2_job: {
          schema: runJob(
            'schema',
            {
              image: ref('var.schema_image'),
              args: [
                '-U',
                ref('var.ddl_user'),
                '-h',
                databaseIP,
                '-p',
                String(deployment.postgres.port),
                deployment.postgres.database,
                '--apply',
                '--file',
                '/schema/postgres.sql',
              ],
              env: [...env({ PGSSLMODE: 'require' }), secretEnv('PGPASSWORD', 'ddl_secret')],
            },
            1800,
            false,
          ),
          ...Object.fromEntries(
            batches.map((batch) => [
              batch.name,
              runJob(
                batch.name,
                {
                  image: backendImage,
                  command: [deployment.commands.batch],
                  args: batch.args,
                  env: runtimeEnv,
                  volume_mounts: keyVolumeMount,
                },
                batch.timeout,
                true,
              ),
            ]),
          ),
        },
        google_cloud_run_v2_job_iam_member: Object.fromEntries(
          batches.map((batch) => [
            batch.name,
            {
              location: region,
              name: ref(`google_cloud_run_v2_job.${batch.name}.name`),
              member: role('scheduler'),
              role: 'roles/run.invoker',
            },
          ]),
        ),
        google_cloud_scheduler_job: Object.fromEntries(
          batches.map((batch) => [
            batch.name,
            {
              name: `${name}-${batch.name}`,
              region,
              schedule: batch.schedule,
              time_zone: 'Etc/UTC',
              http_target: {
                http_method: 'POST',
                uri: `https://run.googleapis.com/v2/projects/${project}/locations/${region}/jobs/${ref(`google_cloud_run_v2_job.${batch.name}.name`)}:run`,
                oauth_token: {
                  service_account_email: ref('google_service_account.scheduler.email'),
                },
              },
              depends_on: [`google_cloud_run_v2_job_iam_member.${batch.name}`],
            },
          ]),
        ),
      },
      output: { public_ip: { value: publicIP }, database_ip: { value: databaseIP } },
    }),
    'infra/docker/Dockerfile.schema': `# ${generated}\nFROM ${deployment.schemaBaseImage}\nCOPY infra/schema/postgres.sql /schema/postgres.sql\n`,
  }
}
