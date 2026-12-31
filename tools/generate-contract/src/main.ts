#!/usr/bin/env bun

import { readFile, writeFile } from 'node:fs/promises'
import { relative, resolve } from 'node:path'
import { discoverGeneratedOpenApi } from '../../workspace/src/workspace.ts'
import {
  collectOperations,
  renderContract,
  renderResponses,
  type OpenAPIDocument,
} from './contract.ts'
import {
  renderModels,
  renderOperations,
  renderTypes,
  type TypedOpenAPIDocument,
} from './typescript.ts'

const root = resolve(import.meta.dir, '../../..')
const valueAfter = (flag: string): string | undefined => {
  const index = process.argv.indexOf(flag)
  return index === -1 ? undefined : process.argv[index + 1]
}
const input = valueAfter('--input') ?? (await discoverGeneratedOpenApi(root))
const output = valueAfter('--output') ?? resolve(root, 'idmagic/shared/spec/operations_gen.go')
const responsesOutput =
  valueAfter('--responses-output') ??
  resolve(root, 'idmagic/shared/http/contract_http/operations_gen.go')
const gatewayInput = resolve(root, 'spec/mcpgateway/generated/openapi/mcpgateway.openapi.json')
const gatewayTypes =
  valueAfter('--gateway-types-output') ?? resolve(root, 'mcpgateway/frontend/src/contract.gen.ts')
const consoleTypes =
  valueAfter('--console-types-output') ?? resolve(root, 'idmagic/frontend/src/contract.gen.ts')
const check = process.argv.includes('--check')

// 画面が api/operations.ts から呼ぶ操作。呼び出しを移すときに足す。
const consoleOperations = [
  'GET /api/admin/v1/applications',
  'GET /api/admin/v1/applications/{id}',
  'PATCH /api/admin/v1/applications/{id}',
]

const document = JSON.parse(await readFile(input, 'utf8')) as OpenAPIDocument & TypedOpenAPIDocument
const operations = collectOperations(document)
const gateway = JSON.parse(await readFile(gatewayInput, 'utf8')) as TypedOpenAPIDocument
const outputs: Array<[string, string]> = [
  [output, renderContract(operations)],
  [responsesOutput, renderResponses(operations)],
  [gatewayTypes, renderTypes(gateway, '/t/{tenant}/admin/api/')],
  [
    consoleTypes,
    `${renderModels(document, (path) => path.startsWith('/api/'))}\n${renderOperations(document, consoleOperations)}`,
  ],
]

if (check) {
  let stale = false
  for (const [path, generated] of outputs) {
    const current = await readFile(path, 'utf8').catch(() => '')
    if (current !== generated) {
      console.error(`${relative(root, path)} is stale; run mise run generate-contract`)
      stale = true
    }
  }
  if (stale) process.exit(1)
} else {
  for (const [path, generated] of outputs) await writeFile(path, generated, 'utf8')
}
