import type { McpResourceServerResponse } from '../types'

// McpClient は、人がサインインして使う AI クライアントである。metadataURL は、そのクライアントが client_id に使う
// クライアント ID メタデータ文書の URL で、公開元が示す値である。
export type McpClient = {
  name: string
  metadataURL: string
  // commands は、MCP サーバーを追加してサインインするコマンドを、実行する順に返す。
  commands: (server: Pick<McpResourceServerResponse, 'name' | 'resource'>) => string[]
}

export const MCP_CLIENTS: McpClient[] = [
  {
    name: 'Claude Code',
    metadataURL: 'https://claude.ai/oauth/claude-code-client-metadata',
    commands: (server) => [
      `claude mcp add --transport http ${commandName(server.name)} ${server.resource}`,
    ],
  },
  {
    name: 'Codex',
    metadataURL: 'https://chatgpt.com/oauth/codex/client.json',
    commands: (server) => [
      `codex mcp add ${commandName(server.name)} --url ${server.resource}`,
      `codex mcp login ${commandName(server.name)}`,
    ],
  },
  {
    name: 'VS Code',
    metadataURL: 'https://vscode.dev/oauth/client-metadata.json',
    commands: (server) => [
      `code --add-mcp '${JSON.stringify({ name: commandName(server.name), type: 'http', url: server.resource })}'`,
    ],
  },
]

// commandName は、登録の名前をコマンドの引数に使える名前へ変える。
function commandName(name: string): string {
  return (
    name
      .trim()
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '') || 'idmagic'
  )
}
