// 上流のツールの取得である。上流の編集と集約の編集が使う。
import { api, state, t } from './lib.js'

const failures = {
  connection_required: () =>
    t(
      `Connect your own account to the external service first: ${state.session.connections_url}`,
      `先に、あなた自身のアカウントで外部サービスに接続してください：${state.session.connections_url}`,
    ),
  unauthorized: () =>
    t(
      'The MCP server requires credentials. Enter the tool names yourself.',
      'MCP サーバーが認証を求めました。ツール名を手で入力してください。',
    ),
  forbidden: () =>
    t(
      'The MCP server or the OAuth client refused the request. Enter the tool names yourself.',
      'MCP サーバーか OAuth クライアントの設定が、要求を拒否しました。ツール名を手で入力してください。',
    ),
  unreachable: () =>
    t(
      'The MCP server could not be reached. Check the URL and that the server is running.',
      'MCP サーバーに接続できませんでした。URL と、サーバーが動いていることを確かめてください。',
    ),
  invalid_response: () =>
    t(
      'The MCP server did not return a usable tool list. Enter the tool names yourself.',
      'MCP サーバーから、使えるツールの一覧が返りませんでした。ツール名を手で入力してください。',
    ),
}

export async function fetchTools(upstream, connectorID) {
  if (!upstream)
    throw new Error(
      t('Enter the destination URL first.', '先に、接続先の URL を入力してください。'),
    )
  const listed = await api('POST', 'tool-listings', {
    upstream,
    ...(connectorID ? { connector_id: connectorID } : {}),
  })
  if (listed.status !== 'fetched') throw new Error(failures[listed.status]())
  return listed
}

export const toolHint = (tool) =>
  tool.destructive_hint
    ? t('Destructive', '破壊的')
    : tool.read_only_hint
      ? t('Read-only', '読み取り専用')
      : ''

// knownTools は、保存した設定だけから分かるツール名を返す。
export const knownTools = (upstream) => [
  ...new Set([
    ...(upstream.rest?.tools ?? []).map((tool) => tool.name),
    ...Object.keys(upstream.tools ?? {}),
  ]),
]
