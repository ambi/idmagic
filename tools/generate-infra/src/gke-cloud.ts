import { deployment, gke } from '../../../infra/parameters.ts'
import {
  cloudRoot,
  cloudVariables,
  databaseIP,
  endpoint,
  networkId,
  project,
  secretAccess,
  tofuExpression as ref,
  tofuFile,
} from './cloud.ts'

export const namespace = deployment.name
export const runtimeSync = 'idmagic-runtime-sync'
export const schemaSync = 'idmagic-schema-sync'
export const edgeName = gke.name

const name = gke.name
const region = deployment.region
const projectNumber = ref('data.google_project.main.number')
const nodeEmail = ref('google_service_account.nodes.email')

function principal(account: string) {
  return `principal://iam.googleapis.com/projects/${projectNumber}/locations/global/workloadIdentityPools/${project}.svc.id.goog/subject/ns/${namespace}/sa/${account}`
}

function secretResource(source: string) {
  return `projects/${ref('var.secret_project_id')}/secrets/${ref(`var.${source}.name`)}/versions/${ref(`var.${source}.version`)}`
}

export function gkeCloudFiles(): Record<string, string> {
  const root = cloudRoot(gke, [
    'container.googleapis.com',
    'secretmanager.googleapis.com',
    'monitoring.googleapis.com',
    'logging.googleapis.com',
  ])
  return {
    'infra/deploy/gke/main.tf.json': tofuFile({
      ...root,
      data: { google_project: { main: { project_id: project } } },
      variable: {
        ...cloudVariables(),
        image_project_id: {
          type: 'string',
          description: 'Artifact Registry の Google Cloud プロジェクト ID。',
        },
      },
      resource: {
        ...root.resource,
        google_compute_subnetwork: {
          main: {
            name,
            region,
            network: networkId,
            ip_cidr_range: gke.network.subnet,
            private_ip_google_access: true,
            secondary_ip_range: [
              { range_name: 'pods', ip_cidr_range: gke.podRange },
              { range_name: 'services', ip_cidr_range: gke.serviceRange },
            ],
          },
        },
        google_compute_global_address: {
          ...root.resource.google_compute_global_address,
          edge: { name: edgeName, depends_on: ['google_project_service.enabled'] },
        },
        google_compute_address: {
          nat: { name: `${name}-nat`, region, depends_on: ['google_project_service.enabled'] },
        },
        google_compute_router: { main: { name, network: networkId, region } },
        google_compute_router_nat: {
          main: {
            name,
            router: ref('google_compute_router.main.name'),
            region,
            nat_ip_allocate_option: 'MANUAL_ONLY',
            nat_ips: [ref('google_compute_address.nat.self_link')],
            source_subnetwork_ip_ranges_to_nat: 'LIST_OF_SUBNETWORKS',
            subnetwork: {
              name: ref('google_compute_subnetwork.main.id'),
              source_ip_ranges_to_nat: ['ALL_IP_RANGES'],
            },
          },
        },
        google_compute_ssl_policy: {
          edge: {
            name: edgeName,
            profile: 'MODERN',
            min_tls_version: 'TLS_1_2',
            depends_on: ['google_project_service.enabled'],
          },
        },
        google_compute_security_policy: {
          edge: {
            name: edgeName,
            description: 'IdMagic の frontend で WAF ルールをプレビューする。',
            rule: [
              {
                action: 'deny(403)',
                priority: 1000,
                preview: true,
                match: { expr: { expression: "evaluatePreconfiguredWaf('sqli-v33-stable')" } },
              },
              {
                action: 'deny(403)',
                priority: 1001,
                preview: true,
                match: { expr: { expression: "evaluatePreconfiguredWaf('xss-v33-stable')" } },
              },
              {
                action: 'allow',
                priority: 2147483647,
                match: { versioned_expr: 'SRC_IPS_V1', config: { src_ip_ranges: ['*'] } },
              },
            ],
            depends_on: ['google_project_service.enabled'],
          },
        },
        google_service_account: {
          nodes: { account_id: `${name}-nodes`, depends_on: ['google_project_service.enabled'] },
        },
        google_project_iam_member: {
          nodes: {
            project,
            role: 'roles/container.defaultNodeServiceAccount',
            member: `serviceAccount:${nodeEmail}`,
          },
        },
        google_artifact_registry_repository_iam_member: {
          nodes: {
            project: ref('var.image_project_id'),
            location: region,
            repository: deployment.images.repository,
            role: 'roles/artifactregistry.reader',
            member: `serviceAccount:${nodeEmail}`,
          },
        },
        google_secret_manager_secret_iam_member: {
          runtime_database: secretAccess('runtime_database_secret', principal(runtimeSync)),
          runtime_keyset: secretAccess('keyset_secret', principal(runtimeSync)),
          schema_password: secretAccess('ddl_secret', principal(schemaSync)),
        },
        google_container_cluster: {
          main: {
            name,
            location: region,
            enable_autopilot: true,
            datapath_provider: 'ADVANCED_DATAPATH',
            deletion_protection: true,
            release_channel: { channel: 'REGULAR' },
            network: networkId,
            subnetwork: ref('google_compute_subnetwork.main.id'),
            ip_allocation_policy: {
              cluster_secondary_range_name: 'pods',
              services_secondary_range_name: 'services',
            },
            private_cluster_config: { enable_private_nodes: true },
            control_plane_endpoints_config: {
              dns_endpoint_config: { allow_external_traffic: true },
              ip_endpoints_config: { enabled: false },
            },
            workload_identity_config: { workload_pool: `${project}.svc.id.goog` },
            secret_sync_config: { enabled: true },
            cluster_autoscaling: { auto_provisioning_defaults: { service_account: nodeEmail } },
            depends_on: [
              'google_project_iam_member.nodes',
              'google_artifact_registry_repository_iam_member.nodes',
              'google_compute_router_nat.main',
            ],
          },
        },
      },
      output: {
        cluster: { value: ref('google_container_cluster.main.name') },
        public_ip: { value: ref('google_compute_global_address.edge.address') },
        egress_ip: { value: ref('google_compute_address.nat.address') },
        overlay_inputs: {
          value: {
            public_host: endpoint,
            database_ip: databaseIP,
            ddl_user: ref('var.ddl_user'),
            runtime_database_secret: secretResource('runtime_database_secret'),
            keyset_secret: secretResource('keyset_secret'),
            ddl_secret: secretResource('ddl_secret'),
          },
        },
      },
    }),
  }
}
