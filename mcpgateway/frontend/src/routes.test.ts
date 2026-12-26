import { expect, test } from 'bun:test'
import { parseRoute, type Route } from './routes'

test.each<[string, Route]>([
  ['', { section: 'servers', screen: 'list' }],
  ['unknown/docs', { section: 'servers', screen: 'detail', id: 'docs' }],
  ['servers', { section: 'servers', screen: 'list' }],
  ['servers/-new', { section: 'servers', screen: 'create' }],
  ['virtual-servers/all', { section: 'virtual-servers', screen: 'detail', id: 'all' }],
  ['oauth-clients/a%2Fb/edit', { section: 'oauth-clients', screen: 'edit', id: 'a/b' }],
  ['connected-accounts/user', { section: 'connected-accounts', screen: 'list' }],
])('%s を画面にする', (path, route) => {
  expect(parseRoute(path)).toEqual(route)
})
