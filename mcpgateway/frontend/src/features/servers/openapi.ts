import type { RESTTool } from '../../api'
import type { Translate } from '../../lib/i18n'

/** Operation は、ツールとして公開できる REST API の操作である。 */
export type Operation = RESTTool & {
  /** endpoint は「GET /orders」の形で、OpenAPI の文書を読んだときだけ持つ。 */
  endpoint?: string
  selected: boolean
}

export type OpenAPIContent = {
  operations: Operation[]
  /** name と baseURL は、文書から決めた入力の候補である。決められなければ空になる。 */
  name: string
  baseURL: string
}

const methods = ['get', 'put', 'post', 'delete', 'patch'] as const

type OperationObject = { operationId?: string; summary?: string; description?: string }

type OpenAPIDocument = {
  info?: { title?: unknown }
  servers?: { url?: string }[]
  paths?: Record<string, Partial<Record<(typeof methods)[number], OperationObject>> | null>
} | null

/** readOpenAPI は OpenAPI の文書から、operationId を持つ操作と、名前とベース URL の候補を取り出す。 */
export function readOpenAPI(text: string, t: Translate): OpenAPIContent {
  let document: OpenAPIDocument
  try {
    document = JSON.parse(text)
  } catch {
    throw new Error(
      t('Choose an OpenAPI document in JSON.', 'JSON 形式の OpenAPI の文書を選んでください。'),
    )
  }
  const operations = Object.entries(document?.paths ?? {}).flatMap(([path, item]) =>
    methods.flatMap((method): Operation[] => {
      const operation = item?.[method]
      if (!operation?.operationId) return []
      const { operationId, summary, description } = operation
      return [
        {
          operation_id: operationId,
          name: operationId.replace(/[^A-Za-z0-9_-]/g, '_'),
          description: summary || description || operationId,
          endpoint: `${method.toUpperCase()} ${path}`,
          selected: false,
        },
      ]
    }),
  )
  if (operations.length === 0)
    throw new Error(
      t(
        'The document has no operation with an operationId.',
        'operationId を持つ操作が、文書にありません。',
      ),
    )
  const server = document?.servers?.[0]?.url ?? ''
  return {
    operations,
    name: publicName(String(document?.info?.title ?? '')),
    // 変数を含む URL と相対の URL は、管理者が決める。
    baseURL: /^https:\/\/[^{}]+$/.test(server) ? server : '',
  }
}

const publicName = (title: string) =>
  title
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 63)
    .replace(/-+$/, '')

/** keepSelected は、文書を差し替えても、選んだ操作の名前と説明を残す。 */
export function keepSelected(found: Operation[], previous: Operation[]): Operation[] {
  const kept = new Map(
    previous
      .filter((operation) => operation.selected)
      .map(({ operation_id, name, description }) => [
        operation_id,
        { name, description, selected: true },
      ]),
  )
  return found.map((operation) => ({ ...operation, ...kept.get(operation.operation_id) }))
}
