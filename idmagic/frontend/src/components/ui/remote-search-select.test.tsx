import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { describe, expect, it, mock } from 'bun:test'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { renderWithRouter } from '../../test/renderWithRouter'
import { REMOTE_SEARCH_LIMIT, RemoteSearchSelect, type SearchSelectOption } from './combobox'

const t = commonDictionary.en

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

async function openAndType(name: string, text: string) {
  const input = screen.getByRole('combobox', { name })
  fireEvent.mouseDown(input)
  fireEvent.change(input, { target: { value: text } })
  return input
}

describe('RemoteSearchSelect', () => {
  it('RemoteSearchSelect offers server results for the typed query', async () => {
    //spec:covers REQ-FRONTEND-007: 入力した語の前後の空白を除いてサーバーへ問い合わせ、返った対象を候補に示し、選ぶと ID と名前を渡す。
    const search = mock(async (query: string) =>
      query === 'zulu'
        ? [{ value: 'user-201', label: 'zulu' }]
        : [{ value: 'user-1', label: 'alice' }],
    )
    const onValueChange = mock()
    await renderWithRouter(
      <RemoteSearchSelect
        value=""
        onValueChange={onValueChange}
        search={search}
        debounceMs={0}
        placeholder="Select a user…"
      />,
    )

    await openAndType('Select a user…', '  zulu  ')

    fireEvent.click(await screen.findByRole('option', { name: 'zulu' }))
    expect(search).toHaveBeenCalledWith('zulu', REMOTE_SEARCH_LIMIT)
    expect(screen.queryByRole('option', { name: 'alice' })).not.toBeInTheDocument()
    expect(onValueChange).toHaveBeenCalledWith('user-201', { value: 'user-201', label: 'zulu' })
  })

  it('keeps the candidates of the latest query when an older response arrives late', async () => {
    //spec:covers REQ-FRONTEND-007: 前の語の検索の応答で、新しい語の候補を置き換えない。
    const pending = new Map<string, ReturnType<typeof deferred<SearchSelectOption[]>>>()
    const search = (query: string) => {
      const request = deferred<SearchSelectOption[]>()
      pending.set(query, request)
      return request.promise
    }
    await renderWithRouter(
      <RemoteSearchSelect
        value=""
        onValueChange={() => {}}
        search={search}
        debounceMs={0}
        placeholder="Select a group…"
      />,
    )

    const input = await openAndType('Select a group…', 'sa')
    await waitFor(() => expect(pending.has('sa')).toBe(true))
    fireEvent.change(input, { target: { value: 'sales' } })
    await waitFor(() => expect(pending.has('sales')).toBe(true))
    await act(async () => {
      pending.get('sales')?.resolve([{ value: 'group-sales', label: 'Sales' }])
    })
    await act(async () => {
      pending.get('sa')?.resolve([{ value: 'group-saas', label: 'SaaS admins' }])
    })

    expect(await screen.findByRole('option', { name: 'Sales' })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: 'SaaS admins' })).not.toBeInTheDocument()
  })

  it('reports a failed search instead of showing no results', async () => {
    //spec:covers REQ-FRONTEND-007: 検索に失敗した場合、候補を空の結果として示さず、失敗を表示する。
    const search = mock(async () => {
      throw new Error('network')
    })
    await renderWithRouter(
      <RemoteSearchSelect
        value=""
        onValueChange={() => {}}
        search={search}
        debounceMs={0}
        placeholder="Select a user…"
      />,
    )

    await openAndType('Select a user…', 'bob')

    expect(await screen.findByText(t.searchFailed)).toBeInTheDocument()
    expect(screen.queryByText(t.noSearchResults)).not.toBeInTheDocument()
  })

  it('asks for a narrower query when the candidates reach the limit', async () => {
    //spec:covers REQ-FRONTEND-007: 候補が上限に達したとき、語を足して絞り込むよう案内する。
    const many = Array.from({ length: REMOTE_SEARCH_LIMIT }, (_, index) => ({
      value: `user-${index}`,
      label: `user${String(index).padStart(2, '0')}`,
    }))
    await renderWithRouter(
      <RemoteSearchSelect
        value=""
        onValueChange={() => {}}
        search={async () => many}
        debounceMs={0}
        placeholder="Select a user…"
      />,
    )

    await openAndType('Select a user…', 'user')

    expect(await screen.findByText(t.refineSearchHint)).toBeInTheDocument()
  })

  it('shows the selected name even when it is not among the candidates', async () => {
    //spec:covers REQ-FRONTEND-007: 選択済みの対象が候補にないとき、その名前を表示し続ける。
    await renderWithRouter(
      <RemoteSearchSelect
        value="user-500"
        selectedOption={{ value: 'user-500', label: 'zoe' }}
        onValueChange={() => {}}
        search={async () => [{ value: 'user-1', label: 'alice' }]}
        debounceMs={0}
        placeholder="Select a user…"
      />,
    )

    expect(screen.getByRole('combobox', { name: 'Select a user…' })).toHaveValue('zoe')
  })
})
