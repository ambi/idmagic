import { describe, expect, it, mock } from 'bun:test'
import { fireEvent, screen } from '@testing-library/react'
import { useState } from 'react'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { RoleDefinition } from '../../types'
import { RoleDefinitionPicker, useAdminGrantConfirmation } from './RoleDefinitionPicker'
import { roleDefinitionPickerDictionary } from './RoleDefinitionPicker.i18n'

const t = roleDefinitionPickerDictionary.en

const definition = (name: string, description: string, builtIn = false): RoleDefinition => ({
  id: builtIn ? `builtin:${name}` : `role-${name}`,
  name,
  description,
  built_in: builtIn,
  created_at: '2026-12-09T00:00:00Z',
  updated_at: '2026-12-09T00:00:00Z',
})

const definitions = [
  definition('admin', 'Tenant administrator', true),
  definition('billing', 'Reads invoices'),
]

// RoleEditor は、選んだロールを保存の要求として記録する、編集画面の最小の組み立てである。
function RoleEditor({ initial, save }: { initial: string[]; save: (roles: string[]) => void }) {
  const [roles, setRoles] = useState(initial)
  const guard = useAdminGrantConfirmation('taro')
  return (
    <>
      <RoleDefinitionPicker definitions={definitions} selected={roles} onChange={setRoles} />
      <button
        type="button"
        onClick={() => guard.confirmIfNeeded(initial, roles, () => save(roles))}
      >
        Save
      </button>
      {guard.dialog}
    </>
  )
}

async function choose(name: string) {
  fireEvent.click(screen.getByRole('button', { name: t.chooseRole }))
  fireEvent.click(await screen.findByRole('option', { name: new RegExp(`^${name} `) }))
}

describe('RoleDefinitionPicker', () => {
  //spec:covers REQ-IDMANAGEMENT-109: 定義だけを説明とともに候補に示し、定義の一覧へのリンクを示す。
  it('offers only the defined roles with their descriptions', async () => {
    await renderWithRouter(<RoleEditor initial={['legacy']} save={mock()} />)

    expect(screen.getByText(t.undefinedRole)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: t.openDefinitions })).toHaveAttribute(
      'href',
      '/admin/roles',
    )
    expect(screen.queryByRole('textbox', { name: /new role/i })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.chooseRole }))
    const options = await screen.findAllByRole('option')
    expect(options.map((option) => option.textContent)).toEqual([
      'admin — Tenant administrator',
      'billing — Reads invoices',
    ])
  })

  //spec:covers REQ-IDMANAGEMENT-109: admin を新しく加える保存は、確認するまで要求しない。
  it('confirms before newly assigning admin', async () => {
    const save = mock()
    await renderWithRouter(<RoleEditor initial={[]} save={save} />)
    await choose('admin')

    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(await screen.findByText(t.adminGrantTitle)).toBeInTheDocument()
    expect(save).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: t.adminGrantConfirm }))
    expect(save).toHaveBeenCalledTimes(1)
    expect(save).toHaveBeenCalledWith(['admin'])
  })

  it('saves without confirmation when admin is already assigned or not added', async () => {
    const save = mock()
    await renderWithRouter(<RoleEditor initial={['admin']} save={save} />)
    await choose('billing')

    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(screen.queryByText(t.adminGrantTitle)).toBeNull()
    expect(save).toHaveBeenCalledWith(['admin', 'billing'])
  })
})
