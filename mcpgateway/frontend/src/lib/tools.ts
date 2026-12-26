// MCP サーバーのツールの取得である。MCP サーバーの編集と仮想 MCP サーバーの編集が使う。
import type { ListedTool, ToolListing, Upstream } from '../api'
import type { Console } from '../console'
import type { Translate } from './i18n'

type FetchedTools = { tools: ListedTool[]; complete: boolean }

export async function fetchTools(
  { api, session, t }: Console,
  upstream: string,
  connectorID?: string,
): Promise<FetchedTools> {
  if (!upstream)
    throw new Error(
      t('Enter the destination URL first.', '先に、接続先の URL を入力してください。'),
    )
  const listed = await api.listTools(upstream, connectorID)
  // ツールのない上流では、応答は tools を省く。
  if (listed.status === 'fetched') return { tools: listed.tools ?? [], complete: listed.complete }
  throw new Error(failure(listed.status, session.connections_url, t))
}

function failure(
  status: Exclude<ToolListing['status'], 'fetched'>,
  connectionsURL: string,
  t: Translate,
): string {
  switch (status) {
    case 'connection_required':
      return t(
        `Connect your own account to the external service first: ${connectionsURL}`,
        `先に、あなた自身のアカウントで外部サービスに接続してください：${connectionsURL}`,
      )
    case 'unauthorized':
      return t(
        'The MCP server requires credentials. Enter the tool names yourself.',
        'MCP サーバーが認証を求めました。ツール名を手で入力してください。',
      )
    case 'forbidden':
      return t(
        'The MCP server or the OAuth client refused the request. Enter the tool names yourself.',
        'MCP サーバーか OAuth クライアントの設定が、要求を拒否しました。ツール名を手で入力してください。',
      )
    case 'unreachable':
      return t(
        'The MCP server could not be reached. Check the URL and that the server is running.',
        'MCP サーバーに接続できませんでした。URL と、サーバーが動いていることを確かめてください。',
      )
    case 'invalid_response':
      return t(
        'The MCP server did not return a usable tool list. Enter the tool names yourself.',
        'MCP サーバーから、使えるツールの一覧が返りませんでした。ツール名を手で入力してください。',
      )
  }
}

export function toolHint(tool: ListedTool, t: Translate): string {
  if (tool.destructive_hint) return t('Destructive', '破壊的')
  return tool.read_only_hint ? t('Read-only', '読み取り専用') : ''
}

/** knownTools は、保存した設定だけから分かるツール名を返す。 */
export const knownTools = (upstream: Upstream): string[] => [
  ...new Set([
    ...(upstream.rest?.tools ?? []).map((tool) => tool.name),
    ...Object.keys(upstream.tools ?? {}),
  ]),
]
