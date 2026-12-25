import type { McpResourceServer } from '../types'

// CLAUDE_CODE_METADATA_URL は Claude Code が client_id に使うクライアント ID メタデータ文書の URL である。
export const CLAUDE_CODE_METADATA_URL = 'https://claude.ai/oauth/claude-code-client-metadata'

// claudeCodeCommand は、MCP サーバーを Claude Code に追加するコマンドを返す (REQ-OAUTH2-119)。
export function claudeCodeCommand(server: McpResourceServer): string {
  const name = server.name
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')
  return `claude mcp add --transport http ${name || 'idmagic'} ${server.resource}`
}
