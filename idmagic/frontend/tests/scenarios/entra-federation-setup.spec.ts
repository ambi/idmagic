import { entraVerificationStatusDictionary } from '../../src/components/EntraVerificationStatusBadge.i18n'
import { unassignedEntraWarningDictionary } from '../../src/components/UnassignedEntraWarning.i18n'
import { microsoft365FederationDictionary } from '../../src/features/admin-applications/Microsoft365Federation.i18n'
import { adminEntraFederationDictionary } from '../../src/features/admin-entra-federation/AdminEntraFederationPage.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  selectDisplayLanguage,
  clickEnabledButtonByText,
  clickLinkByHrefSuffix,
  clickLinkByText,
  navigateAndLogin,
  openPage,
  removeEntraFederationInPage,
  setInputValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

const domain = 'entra-setup.example.test'
const tenantID = '0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0'

//spec:covers REQ-FRONTEND-006: 作成の画面の入口から割り当てなしで登録でき、割り当てのない間はアプリとドメインの詳細で適用の危険を警告し、ドメインの作成と再訪で未確認の状態を見せ、適用用のスクリプトと照合の操作を案内すること。
//spec:covers REQ-WSFEDERATION-001: Microsoft Entra ID のアプリを登録してアプリの詳細へ移り、そこから追加したドメインの詳細で、再読み込みしても未確認の状態と手順を示し、アプリの詳細も未確認と示し、拒否された観測文書を入力に残すこと。
test('administrator registers Microsoft Entra ID, adds a domain and revisits its unverified guidance', async () => {
  const view = await openPage()
  let originalAttributes: string | undefined
  try {
    await navigateAndLogin(view, '/admin/applications/new', 'admin-application-create')
    await selectDisplayLanguage(view, 'ja')
    await clickLinkByHrefSuffix(view, '/admin/applications/entra-id/new')
    await waitForPage(view, 'admin-entra-id-register')
    originalAttributes = (await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      const schema = await api.getTenantUserAttributeSchema()
      const rps = await api.listWsFedRelyingParties()
      if (rps.some(rp => rp.entra_profile)) throw new Error('Entra fixture already exists')
      await api.updateTenantUserAttributeSchema(account.csrf_token, [...schema.attributes, {
        key: 'entra_setup_anchor', type: 'string', multi_valued: false, required: false,
        editable_by_user: false, unique: true, visibility: 'admin_readable', pii: false,
      }])
      return JSON.stringify(schema.attributes)
    })()`)) as string
    await setInputValue(view, '#entra_tenant_id', tenantID)
    await clickEnabledButtonByText(view, adminEntraFederationDictionary.ja.confirmRegistration)
    await waitForPage(view, 'admin-application-detail')
    const applicationPath = new URL(view.url).pathname
    await waitForText(view, microsoft365FederationDictionary.ja.microsoft365Heading)
    await waitForText(view, tenantID)
    // 登録は割り当てを求めないので、割り当てるまで適用の危険を警告する。
    await waitForText(view, unassignedEntraWarningDictionary.ja.unassignedWarning)

    await clickLinkByText(view, microsoft365FederationDictionary.ja.addDomainFederation)
    await waitForPage(view, 'admin-entra-federation-add')
    await setInputValue(view, '#entra_domain', domain)
    await view.evaluate(`document.querySelector('summary').click()`)
    await clickButtonByText(view, adminEntraFederationDictionary.ja.sourceAnchorChange)
    await setInputValue(view, '#entra_source_anchor', 'entra_setup_anchor')
    await clickButtonByText(view, adminEntraFederationDictionary.ja.save)
    await waitForPage(view, 'admin-entra-federation-domain')
    expect(new URL(view.url).pathname).toBe(`${applicationPath}/entra/${domain}`)
    await waitForText(view, `${domain} のドメインフェデレーションを保存しました。`)
    await waitForText(view, unassignedEntraWarningDictionary.ja.unassignedWarning)

    // 再訪問しても、保存し直さずに同じ状態と手順を読める。
    await view.navigate(`${uiOrigin}${applicationPath}/entra/${domain}`)
    await waitForPage(view, 'admin-entra-federation-domain')
    await waitForText(view, entraVerificationStatusDictionary.ja.statusUnverified)
    await waitForText(view, adminEntraFederationDictionary.ja.copySetupScript)
    await waitForText(view, adminEntraFederationDictionary.ja.statusUnverifiedDescription)
    const scripts = (await view.evaluate(
      `Array.from(document.querySelectorAll('pre code'), node => node.textContent)`,
    )) as string[]
    expect(scripts.some((s) => s.includes(`Connect-MgGraph -TenantId '${tenantID}'`))).toBe(true)
    expect(scripts.some((s) => s.includes('idmagic.entra-federation-observation.v1'))).toBe(true)
    expect(
      scripts.some((s) => s.includes(`New-MgDomainFederationConfiguration -DomainId '${domain}'`)),
    ).toBe(true)

    // 形式の違う文書は拒否され、入力に残る。
    const rejected = JSON.stringify({ format: 'something-else' })
    await view.evaluate(
      `document.querySelector('#entra_observation').closest('details').open = true`,
    )
    await setInputValue(view, '#entra_observation', rejected)
    await clickButtonByText(view, adminEntraFederationDictionary.ja.checkedAtLabel)
    await waitForText(view, '取り込めませんでした')
    expect(await view.evaluate(`document.querySelector('#entra_observation').value`)).toBe(rejected)
    await waitForText(view, entraVerificationStatusDictionary.ja.statusUnverified)

    await view.navigate(`${uiOrigin}${applicationPath}`)
    await waitForPage(view, 'admin-application-detail')
    const row = (await view.evaluate(
      `document.querySelector('[data-domain="${domain}"]')?.textContent ?? ''`,
    )) as string
    expect(row).toContain(entraVerificationStatusDictionary.ja.statusUnverified)
  } finally {
    try {
      if (originalAttributes !== undefined) {
        await view.evaluate(`(async () => {
          const api = await import('/src/api.ts')
          const account = await api.request('/api/auth/account')
          ${removeEntraFederationInPage}
          await api.updateTenantUserAttributeSchema(account.csrf_token, ${originalAttributes})
        })()`)
      }
    } finally {
      view.close()
    }
  }
}, 90_000)
