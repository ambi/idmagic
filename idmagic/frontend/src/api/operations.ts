import type { Operations } from '../contract.gen'
import { conditionalAdminRequest, type Page, request, requestPage } from './core'

// 契約から生成した操作の型で、経路、引数、本文、応答を検査する呼び出しである。
// 通信、テナントの経路、トークン、エラーの変換、ETag の記録は core の共通の処理が担当する。

type Operation = keyof Operations
type PagedOperation = {
  [O in Operation]: Operations[O] extends { paged: true } ? O : never
}[Operation]

// OperationInput は操作が受ける値である。更新には CSRF トークンを必須にし、
// 編集の基準にした本文 (snapshot) は、If-Match を受ける操作にだけ渡せる。
export type OperationInput<O extends Operation> = Pick<
  Operations[O],
  Extract<keyof Operations[O], 'params' | 'query' | 'body'>
> &
  (O extends `GET ${string}` ? unknown : { csrfToken: string }) &
  (Operations[O] extends { conditional: true } ? { snapshot?: object } : unknown)

type RawInput = {
  params?: Record<string, string>
  query?: Record<string, string | number | boolean | undefined>
  body?: unknown
  csrfToken?: string
  snapshot?: object
}

function prepare(operation: Operation, input: RawInput): [url: string, init?: RequestInit] {
  const [method, template] = operation.split(' ')
  const path = template.replace(/\{(\w+)\}/g, (_, name: string) =>
    encodeURIComponent(input.params?.[name] ?? ''),
  )
  const query = new URLSearchParams()
  for (const [name, value] of Object.entries(input.query ?? {})) {
    if (value !== undefined) query.set(name, String(value))
  }
  const url = query.size > 0 ? `${path}?${query}` : path
  if (method === 'GET') return [url]
  return [url, conditionalAdminRequest(input.csrfToken ?? '', method, input.body, input.snapshot)]
}

export function callOperation<O extends Operation>(
  operation: O,
  input: OperationInput<O>,
): Promise<Operations[O]['response']> {
  return request(...prepare(operation, input as RawInput))
}

export function callPagedOperation<O extends PagedOperation>(
  operation: O,
  input: OperationInput<O>,
): Promise<Page<Operations[O]['response']>> {
  return requestPage(...prepare(operation, input as RawInput))
}
