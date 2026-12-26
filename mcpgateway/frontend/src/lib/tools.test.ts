import { expect, test } from 'bun:test'
import type { ToolListing } from '../api'
import type { Console } from '../console'
import { fetchTools } from './tools'

test('ツールのない上流は、空の一覧として扱う', async () => {
  const listing: ToolListing = { status: 'fetched', complete: true }
  const console = {
    api: { listTools: async () => listing },
    session: { connections_url: '' },
    t: (en: string) => en,
  } as unknown as Console
  expect(await fetchTools(console, 'https://docs.example.com/mcp')).toEqual({
    tools: [],
    complete: true,
  })
})
