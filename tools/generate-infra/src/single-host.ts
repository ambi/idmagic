import { readFile } from 'node:fs/promises'
import { deployment, singleHost } from '../../../infra/parameters.ts'
import { tofuFile } from './cloud.ts'

export async function singleHostFiles(): Promise<Record<string, string>> {
  const template = await readFile(
    new URL('../templates/single-host.compose.yaml.tmpl', import.meta.url),
    'utf8',
  )
  const values: Record<string, string | number> = {
    name: deployment.name,
    postgresPort: deployment.postgres.port,
    postgresDatabase: deployment.postgres.database,
    postgresUser: singleHost.databaseUser,
    postgresMajor: deployment.postgres.major,
    persistence: deployment.runtime.persistence,
    signingKeys: deployment.runtime.signingKeys,
    dataKeys: deployment.runtime.dataKeys,
    apiPort: singleHost.apiPort,
    workerCommand: deployment.commands.worker,
    batchCommand: deployment.commands.batch,
    seedCommand: deployment.commands.seed,
    httpPort: deployment.ports.http,
    httpsPort: deployment.ports.https,
    frontendAddress: singleHost.frontendAddress,
    composeSubnet: singleHost.composeSubnet,
  }
  const compose = template.replaceAll(/@\{(\w+)\}/g, (_, key: string) => {
    const value = values[key]
    if (value === undefined) throw new Error(`単一ホストの未定義のパラメーター ${key}`)
    return String(value)
  })
  const tofu = {
    locals: {
      deployment_name: singleHost.name,
      region: deployment.region,
      zone: singleHost.zone,
      vpc_subnet: singleHost.vpcSubnet,
      web_ports: [String(deployment.ports.http), String(deployment.ports.https)],
      iap_source_range: singleHost.iap.sourceRange,
      iap_port: String(singleHost.iap.port),
      image_repository: deployment.images.repository,
      machine_type: singleHost.machineType,
      boot_disk_type: singleHost.bootDisk.type,
      boot_disk_size: singleHost.bootDisk.size,
    },
  }
  return {
    'infra/deploy/single-host/compose.yaml':
      '# 生成物。infra/parameters.ts と tools/generate-infra/templates/single-host.compose.yaml.tmpl を編集し、mise run generate-infra を実行する。\n' +
      compose,
    'infra/deploy/single-host/tofu/parameters.tf.json': tofuFile(tofu),
    'infra/deploy/single-host/bootstrap/parameters.tf.json': tofuFile({
      locals: { state_region: deployment.region.toUpperCase() },
    }),
  }
}
