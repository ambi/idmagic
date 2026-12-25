import { stageAssignmentsDictionary } from '../../src/features/mcp-assignments/stageAssignments.i18n'
import { chooseSearchOption, setSelectValue, uiOrigin, waitForPage, waitForText } from './fixtures'

const stages = stageAssignmentsDictionary.en

type Stage = 'use_read' | 'use_reversible' | 'use_all'

const stageLabel: Record<Stage, string> = {
  use_read: stages.stageUseRead,
  use_reversible: stages.stageUseReversible,
  use_all: stages.stageUseAll,
}

// connectionPath は、表示名で登録した接続先の画面のパスを管理 API から求める。
export async function connectionPath(view: Bun.WebView, name: string): Promise<string> {
  const id = await view.evaluate<string>(`(async () => {
    const api = await import('/src/api.ts')
    const servers = await api.listMcpResourceServers()
    return servers.find(server => server.name === ${JSON.stringify(name)}).id
  })()`)
  return `/realms/default/admin/mcp-resource-servers/${encodeURIComponent(id)}`
}

// assignStage は、接続先の画面で主体に段階を割り当てる。割当済みなら行の段階を変え、未割当なら追加の欄で割り当てる。
export async function assignStage(
  view: Bun.WebView,
  path: string,
  kind: 'user' | 'group' | 'agent',
  name: string,
  stage: Stage,
): Promise<void> {
  await view.navigate(`${uiOrigin}${path}`)
  await waitForPage(view, 'admin-mcp-resource-server-detail')
  const rowLabel = `${stages.stage}: ${name}`
  const assigned = await view.evaluate<boolean>(
    `document.querySelector(${JSON.stringify(`[aria-label="${rowLabel}"]`)}) !== null`,
  )
  const label = stageLabel[stage]
  if (assigned) {
    await setSelectValue(view, `[aria-label="${rowLabel}"]`, stage)
    await view.evaluate(`[...document.querySelectorAll('tbody tr')]
      .find(row => row.querySelector(${JSON.stringify(`[aria-label="${rowLabel}"]`)}))
      ?.querySelectorAll('button')
      .forEach(button => { if (button.textContent.trim() === ${JSON.stringify(stages.change)}) button.click() })`)
    await waitForText(view, stages.stageChanged.replace('{name}', name).replace('{stage}', label))
    return
  }
  // 主体の区分ごとに節が分かれ、同じ名前の欄とボタンを持つので、節の id で選ぶ。
  const audience = kind === 'agent' ? 'agents' : 'users'
  await setSelectValue(view, `#${audience}-kind`, kind)
  await chooseSearchOption(view, `#${audience}-subject`, name, name)
  await setSelectValue(view, `#${audience}-stage`, stage)
  await view.evaluate(
    `document.querySelector('form[aria-labelledby="${audience}-add"] button[type="submit"]').click()`,
  )
  await waitForText(view, stages.assigned.replace('{stage}', label).replace('{name}', name))
}
