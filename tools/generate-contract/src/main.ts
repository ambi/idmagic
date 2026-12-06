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

const root = resolve(import.meta.dir, '../../..')
const valueAfter = (flag: string): string | undefined => {
  const index = process.argv.indexOf(flag)
  return index === -1 ? undefined : process.argv[index + 1]
}
const input = valueAfter('--input') ?? (await discoverGeneratedOpenApi(root))
const output = valueAfter('--output') ?? resolve(root, 'backend/shared/spec/operations_gen.go')
const responsesOutput =
  valueAfter('--responses-output') ??
  resolve(root, 'backend/shared/http/contract_http/operations_gen.go')
const check = process.argv.includes('--check')

const document = JSON.parse(await readFile(input, 'utf8')) as OpenAPIDocument
const operations = collectOperations(document)
const outputs: Array<[string, string]> = [
  [output, renderContract(operations)],
  [responsesOutput, renderResponses(operations)],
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
