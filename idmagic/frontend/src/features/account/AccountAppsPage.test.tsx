import type { MyApplication, PortalApplicationCategory } from '../../types'
import { KeyboardSensor, PointerSensor, useSensor, useSensors } from '@dnd-kit/core'
import { describe, it, expect, mock } from 'bun:test'
import { screen, fireEvent } from '@testing-library/react'
import { renderWithRouter as renderWithRouterBase } from '../../test/renderWithRouter'
import { AccountAppsPresentation, buildSections } from './AccountAppsPage'
import { accountAppsDictionary } from './AccountAppsPage.i18n'

const renderWithRouter = (ui: Parameters<typeof renderWithRouterBase>[0]) =>
  renderWithRouterBase(ui, { locale: 'ja' })

const appA: MyApplication = {
  id: 'app-a',
  name: 'App A',
  kind: 'weblink',
  category_ids: ['cat-1'],
}
const appB: MyApplication = {
  id: 'app-b',
  name: 'App B',
  kind: 'weblink',
  category_ids: [],
  launch_url: 'https://example.com',
}

describe('buildSections', () => {
  const categories: PortalApplicationCategory[] = [{ id: 'cat-1', name: 'カテゴリ1' }]

  it('groups apps by their assigned category, preserving order', async () => {
    const sections = buildSections([appA, appB], categories)
    expect(sections).toEqual([
      { key: 'cat-1', name: 'カテゴリ1', apps: [appA] },
      { key: '__uncategorized__', name: 'その他', apps: [appB] },
    ])
  })

  it('omits empty sections', async () => {
    const sections = buildSections([appB], categories)
    expect(sections.map((s) => s.key)).toEqual(['__uncategorized__'])
  })

  it('returns no sections for an empty app list', async () => {
    expect(buildSections([], categories)).toEqual([])
  })
})

function Wrapper(props: Partial<Parameters<typeof AccountAppsPresentation>[0]>) {
  const sensors = useSensors(useSensor(PointerSensor), useSensor(KeyboardSensor))
  const base = {
    username: 'taro',
    isAdmin: false,
    order: [appA, appB],
    categories: [],
    activeApp: null,
    saving: false,
    error: null,
    sensors,
    onDragStart: mock(),
    onDragEnd: mock(),
    onDragCancel: mock(),
    onLaunch: mock(),
  }
  return <AccountAppsPresentation {...base} {...props} />
}

describe('AccountAppsPresentation', () => {
  it('shows an empty state when there are no apps', async () => {
    await renderWithRouter(<Wrapper order={[]} />)
    expect(screen.getByText('利用できるアプリはまだありません。')).toBeInTheDocument()
  })

  it('renders app tiles', async () => {
    await renderWithRouter(<Wrapper />)
    expect(screen.getByText('App A')).toBeInTheDocument()
    expect(screen.getByText('App B')).toBeInTheDocument()
  })

  it('shows a saving indicator while persisting order', async () => {
    await renderWithRouter(<Wrapper saving />)
    expect(screen.getByText(accountAppsDictionary.ja.saving)).toBeInTheDocument()
  })

  it('shows an error message when present', async () => {
    await renderWithRouter(<Wrapper error="失敗しました" />)
    expect(screen.getByText('失敗しました')).toBeInTheDocument()
  })

  it('calls onLaunch when a launchable tile is clicked', async () => {
    const onLaunch = mock()
    await renderWithRouter(<Wrapper onLaunch={onLaunch} />)
    fireEvent.click(screen.getByText('App B'))
    expect(onLaunch).toHaveBeenCalledWith(appB)
  })
})
