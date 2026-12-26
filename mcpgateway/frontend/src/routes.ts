export const sections = [
  'servers',
  'virtual-servers',
  'oauth-clients',
  'connected-accounts',
] as const

export type Section = (typeof sections)[number]

export type Route =
  | { section: Section; screen: 'list' | 'create' }
  | { section: Section; screen: 'detail' | 'edit'; id: string }

const isSection = (name: string | undefined): name is Section =>
  sections.some((section) => section === name)

/** parseRoute は、管理画面の URL の base より後ろから画面を選ぶ。知らない経路は最初の一覧にする。 */
export function parseRoute(path: string): Route {
  const [name, id, action] = path.split('/').filter(Boolean).map(decodeURIComponent)
  const section = isSection(name) ? name : 'servers'
  if (id === undefined || section === 'connected-accounts') return { section, screen: 'list' }
  // 名前と識別子はハイフンで始められないので、登録の画面と重ならない。
  if (id === '-new') return { section, screen: 'create' }
  return { section, screen: action === 'edit' ? 'edit' : 'detail', id }
}
