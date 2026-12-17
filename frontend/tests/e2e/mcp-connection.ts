import { adminMcpResourceServerDetailDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServerDetailPage.i18n'
import {
  chooseSearchOption,
  clickButtonByText,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

const detail = adminMcpResourceServerDetailDictionary.en

type Stage = 'use_read' | 'use_reversible' | 'use_all'

const stageLabel: Record<Stage, string> = {
  use_read: detail.stageUseRead,
  use_reversible: detail.stageUseReversible,
  use_all: detail.stageUseAll,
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
  const rowLabel = `${detail.subjectStage}: ${name}`
  const assigned = await view.evaluate<boolean>(
    `document.querySelector(${JSON.stringify(`[aria-label="${rowLabel}"]`)}) !== null`,
  )
  const label = stageLabel[stage]
  if (assigned) {
    await setSelectValue(view, `[aria-label="${rowLabel}"]`, stage)
    await view.evaluate(`[...document.querySelectorAll('tbody tr')]
      .find(row => row.querySelector(${JSON.stringify(`[aria-label="${rowLabel}"]`)}))
      ?.querySelectorAll('button')
      .forEach(button => { if (button.textContent.trim() === ${JSON.stringify(detail.changeStage)}) button.click() })`)
    await waitForText(view, detail.stageChanged.replace('{name}', name).replace('{stage}', label))
    return
  }
  await setSelectValue(view, '#stage-kind', kind)
  await chooseSearchOption(view, detail.subjectName, name, name)
  await setSelectValue(view, '#stage-stage', stage)
  await clickButtonByText(view, detail.add)
  await waitForText(view, detail.assigned.replace('{stage}', label).replace('{name}', name))
}
