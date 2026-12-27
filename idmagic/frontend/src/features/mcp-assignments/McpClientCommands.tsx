import type { McpResourceServerResponse } from '../../types'
import { CopyableValue } from '../../components/CopyableValue'
import { useDictionary } from '../../lib/i18n'
import type { McpClient } from '../../lib/mcpClients'
import { mcpAssignmentsDictionary } from './mcpAssignments.i18n'

// McpClientCommands は、MCP サーバーを AI クライアントに追加するコマンドを示す (REQ-OAUTH2-119)。
export function McpClientCommands({
  client,
  server,
}: {
  client: McpClient
  server: McpResourceServerResponse
}) {
  const t = useDictionary(mcpAssignmentsDictionary)
  return (
    <CopyableValue
      multiline
      value={client.commands(server).join('\n')}
      copyLabel={t.copyCommand.replace('{client}', client.name).replace('{server}', server.name)}
    />
  )
}
