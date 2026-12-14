import { deployment } from '../../../infra/parameters.ts'

type CloudProfile = {
  name: string
  network: { subnet: string; databaseRange: string; databasePrefix: number }
  sql: { tier: string; availability: string; diskSize: number }
}

export const generated =
  '生成物。infra/parameters.ts と tools/generate-infra を編集し、mise run generate-infra を実行する。'

export function tofuExpression(expression: string): string {
  return `\${${expression}}`
}

export function tofuFile(config: object): string {
  return `${JSON.stringify({ '//': generated, ...config }, null, 2)}\n`
}

export const project = tofuExpression('var.project_id')
export const endpoint = tofuExpression('var.public_host')
export const secretProject = tofuExpression('var.secret_project_id')
export const databaseIP = tofuExpression('google_sql_database_instance.main.private_ip_address')
export const networkName = tofuExpression('google_compute_network.main.name')
export const networkId = tofuExpression('google_compute_network.main.id')
export const subnetName = tofuExpression('google_compute_subnetwork.main.name')
export const hostnamePattern =
  '^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?[.])+[a-z](?:[a-z0-9-]{0,61}[a-z0-9])?$'
export const ddlRolePattern = '^[a-z_][a-z0-9_]{0,62}$'

function variable(description: string, condition?: string, error?: string) {
  return {
    type: 'string',
    description,
    ...(condition && {
      validation: { condition: tofuExpression(condition), error_message: error },
    }),
  }
}

export function digestImage(name: string, description: string) {
  return variable(
    description,
    `can(regex("^[a-z0-9][a-z0-9._:/-]*@sha256:[0-9a-f]{64}$", var.${name})) && !endswith(var.${name}, "${'0'.repeat(64)}")`,
    'Supply an image by sha256 digest.',
  )
}

export function secretVersion(name: string, description: string, differentFrom: string[] = []) {
  const conditions = [
    `can(regex("^[A-Za-z0-9_-]+$", var.${name}.name))`,
    `can(regex("^[1-9][0-9]*$", var.${name}.version))`,
    ...differentFrom.map((other) => `var.${name}.name != var.${other}.name`),
  ]
  return {
    type: 'object({name=string, version=string})',
    description,
    validation: {
      condition: tofuExpression(conditions.join(' && ')),
      error_message: 'Supply a distinct Secret Manager name and an explicit numeric version.',
    },
  }
}

export function cloudVariables() {
  return {
    project_id: variable('デプロイ先の Google Cloud プロジェクト ID。'),
    public_host: variable(
      '公開 DNS ホスト名。',
      `length(var.public_host) <= 253 && can(regex("${hostnamePattern}", var.public_host))`,
      'Supply a DNS hostname without a URL scheme or path.',
    ),
    secret_project_id: variable('シークレットを保持する Google Cloud プロジェクト ID。'),
    runtime_database_secret: secretVersion(
      'runtime_database_secret',
      'アプリケーション用 PostgreSQL 接続 URL の参照。',
    ),
    keyset_secret: secretVersion('keyset_secret', 'データ暗号化用マスター鍵セットの参照。', [
      'runtime_database_secret',
    ]),
    ddl_secret: secretVersion('ddl_secret', 'DDL ロールの PostgreSQL パスワードの参照。', [
      'runtime_database_secret',
      'keyset_secret',
    ]),
    ddl_user: variable(
      'スキーマ管理用 PostgreSQL ロール名。',
      `can(regex("${ddlRolePattern}", var.ddl_user))`,
      'Supply a PostgreSQL role name with lowercase letters, numbers, and underscores.',
    ),
  }
}

export function cloudRoot(profile: CloudProfile, services: string[]) {
  return {
    terraform: {
      required_version: '~> 1.13.0',
      required_providers: { google: { source: 'hashicorp/google', version: '8.12.0' } },
      backend: { gcs: { prefix: `idmagic/${profile.name}` } },
    },
    provider: { google: { project, region: deployment.region } },
    resource: {
      google_project_service: {
        enabled: {
          for_each: tofuExpression(
            `toset(${JSON.stringify([
              'compute.googleapis.com',
              'sqladmin.googleapis.com',
              'servicenetworking.googleapis.com',
              'iam.googleapis.com',
              ...services,
            ])})`,
          ),
          service: tofuExpression('each.value'),
          disable_on_destroy: false,
        },
      },
      google_compute_network: {
        main: {
          name: profile.name,
          auto_create_subnetworks: false,
          depends_on: ['google_project_service.enabled'],
        },
      },
      google_compute_global_address: {
        database: {
          name: `${profile.name}-sql`,
          address_type: 'INTERNAL',
          purpose: 'VPC_PEERING',
          address: profile.network.databaseRange,
          prefix_length: profile.network.databasePrefix,
          network: networkId,
        },
      },
      google_service_networking_connection: {
        database: {
          network: networkId,
          service: 'servicenetworking.googleapis.com',
          reserved_peering_ranges: [tofuExpression('google_compute_global_address.database.name')],
        },
      },
      google_sql_database_instance: {
        main: {
          name: profile.name,
          region: deployment.region,
          database_version: `POSTGRES_${deployment.postgres.major}`,
          deletion_protection: true,
          settings: {
            edition: 'ENTERPRISE',
            tier: profile.sql.tier,
            availability_type: profile.sql.availability,
            disk_size: profile.sql.diskSize,
            disk_autoresize: true,
            deletion_protection_enabled: true,
            backup_configuration: { enabled: true, point_in_time_recovery_enabled: true },
            ip_configuration: {
              ipv4_enabled: false,
              private_network: networkId,
              ssl_mode: 'ENCRYPTED_ONLY',
            },
          },
          depends_on: ['google_service_networking_connection.database'],
        },
      },
      google_sql_database: {
        main: {
          name: deployment.postgres.database,
          instance: tofuExpression('google_sql_database_instance.main.name'),
        },
      },
    },
  }
}

export function secretAccess(source: string, member: string) {
  return {
    project: secretProject,
    secret_id: tofuExpression(`var.${source}.name`),
    role: 'roles/secretmanager.secretAccessor',
    member,
  }
}

export const runtimeEnvironment = {
  PERSISTENCE: deployment.runtime.persistence,
  KEY_PROVIDER: deployment.runtime.signingKeys,
  DATA_KEY_PROVIDER: deployment.runtime.dataKeys,
}
