import { expect, test } from 'bun:test'
import { screen } from '@testing-library/react'
import { ConsentPage } from './ConsentPage'
import { renderWithRouter } from '../../test/renderWithRouter'

//spec:covers REQ-OAUTH2-008: 登録したスコープの説明を画面の言語で示し、なければもう一方の言語で示し、スコープの名前も残す。
test('consent shows registered scope descriptions with the scope names', async () => {
  await renderWithRouter(
    <ConsentPage
      csrfToken="csrf"
      clientName="Agent"
      scopes={['docs.read', 'docs.write', 'docs.delete']}
      scopeDescriptions={{
        'docs.read': { ja: '文書を読む', en: 'Read documents' },
        'docs.write': { ja: '文書を変更する' },
      }}
    />,
  )
  for (const text of [
    'Read documents',
    'docs.read',
    '文書を変更する',
    'docs.write',
    'docs.delete',
  ]) {
    expect(screen.getByText(text)).toBeTruthy()
  }
  expect(screen.queryByText('文書を読む')).toBeNull()
  expect(screen.getAllByText('Additional permission requested by this application')).toHaveLength(1)
})

//spec:covers REQ-OAUTH2-008: 同意の画面が、アプリケーションの名前と同意の有効な期間を示す。
test('consent names the application and how long the access lasts', async () => {
  await renderWithRouter(<ConsentPage csrfToken="csrf" clientName="Agent" scopes={['openid']} />)
  expect(screen.getByText('Agent')).toBeTruthy()
  expect(screen.getByText(/lasts for 365 days/)).toBeTruthy()
})
