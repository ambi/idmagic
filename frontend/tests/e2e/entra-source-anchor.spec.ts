import { adminDirectoryConnectorsDictionary } from '../../src/features/admin-directory-connectors/AdminDirectoryConnectorsPage.i18n'
import { adminEntraFederationDictionary } from '../../src/features/admin-entra-federation/AdminEntraFederationPage.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { expect, test } from 'bun:test'
import {
  openWebView,
  navigateAndLogin,
  waitForPage,
  clickButtonByText,
  registerMicrosoft365InPage,
  removeEntraFederationInPage,
  setInputValue,
  waitForText,
  uiOrigin,
} from './fixtures'

// sourceAnchorField は、ImmutableID の保存先の入力欄の値と、読み取り専用かどうかを返す。
const sourceAnchorField = `(() => {
  const field = document.querySelector('#entra_source_anchor')
  return field && { value: field.value, readOnly: field.readOnly }
})()`

const entraTenantID = '2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e'

// registerApplication は、ページの中で Microsoft Entra ID のアプリを登録し、その ID を返す。Entra の連携は
// アプリが所有するので、ドメインの追加の画面はアプリの下にある。
async function registerApplication(view: Bun.WebView): Promise<string> {
  return (await view.evaluate(`(async () => {
    const api = await import('/src/api.ts')
    const account = await api.request('/api/auth/account')
    return ${registerMicrosoft365InPage(entraTenantID)}
  })()`)) as string
}

// openAddPage は、ログインして Microsoft Entra ID のアプリを登録し、そのアプリのドメインの追加の画面を開く。
async function openAddPage(view: Bun.WebView): Promise<string> {
  await navigateAndLogin(view, '/admin/applications', 'admin-applications')
  await clickButtonByText(view, commonDictionary.en.japanese)
  const applicationID = await registerApplication(view)
  await view.navigate(`${uiOrigin}/admin/applications/${applicationID}/entra/new`)
  await waitForPage(view, 'admin-entra-federation-add')
  return applicationID
}

// cleanUpEntra は、spec が登録した Microsoft Entra ID のアプリを、構成したドメインとともに外す。
async function cleanUpEntra(view: Bun.WebView): Promise<void> {
  await view.evaluate(`(async () => {
    const api = await import('/src/api.ts')
    const account = await api.request('/api/auth/account')
    ${removeEntraFederationInPage}
  })()`)
}

//spec:covers REQ-WSFEDERATION-001: 正式な追加と編集の経路で、内部キーの入力なしに保存し、既存の独自属性を保持すること。
test('Entra の通常設定と既存の独自属性を保持する', async () => {
  const view = await openWebView({ width: 1280, height: 1400 })
  let originalAttributes: string | undefined
  try {
    const applicationID = await openAddPage(view)
    originalAttributes = (await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      const schema = await api.getTenantUserAttributeSchema()
      const rps = await api.listWsFedRelyingParties()
      if (rps.some(rp => rp.entra_profile?.domains?.length)) throw new Error('Entra fixture already exists')
      return JSON.stringify(schema.attributes)
    })()`)) as string
    // 保存先は読み取り専用の入力欄に初期値を示し、変更の操作なしには編集できない。
    expect(await view.evaluate(sourceAnchorField)).toEqual({
      value: 'on_premises_immutable_id',
      readOnly: true,
    })
    await waitForText(view, adminEntraFederationDictionary.ja.immutableIdHeading)
    await waitForText(view, 'mS-DS-ConsistencyGuid')
    await waitForText(view, 'objectGUID')
    await waitForText(view, 'Get-MgUser')
    await setInputValue(view, '#entra_domain', 'immutable-default.example.test')
    await clickButtonByText(view, adminEntraFederationDictionary.ja.save)
    await waitForPage(view, 'admin-entra-federation-domain')
    expect(
      await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      return (await api.getEntraFederationDomain(${JSON.stringify(applicationID)}, 'immutable-default.example.test')).profile.source_anchor_attribute
    })()`),
    ).toBe('on_premises_immutable_id')
    // 既存の独自属性で構成した連携を、新しく登録したアプリで用意する。
    await cleanUpEntra(view)
    const legacyApplicationID = (await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      await api.updateTenantUserAttributeSchema(account.csrf_token, [...${originalAttributes}, {
        key: 'legacy_anchor', type: 'string', multi_valued: false, required: false,
        editable_by_user: false, unique: true, visibility: 'admin_readable', pii: false,
      }])
      const applicationID = ${registerMicrosoft365InPage(entraTenantID)}
      await api.configureEntraFederation(account.csrf_token, applicationID, {
        domain: 'immutable-legacy.example.test', source_anchor_attribute: 'legacy_anchor',
      })
      return applicationID
    })()`)) as string
    await view.navigate(
      `${uiOrigin}/admin/applications/${legacyApplicationID}/entra/immutable-legacy.example.test/edit`,
    )
    await waitForPage(view, 'admin-entra-federation-edit')
    expect(await view.evaluate(sourceAnchorField)).toEqual({
      value: 'legacy_anchor',
      readOnly: true,
    })
    await setInputValue(view, '#entra_issuer', 'urn:immutable:updated')
    await clickButtonByText(view, adminEntraFederationDictionary.ja.save)
    await waitForPage(view, 'admin-entra-federation-domain')
    await waitForText(view, 'legacy_anchor')
    await waitForText(view, 'urn:immutable:updated')
    await view.navigate(`${uiOrigin}/admin/applications/${legacyApplicationID}/entra/new`)
    await waitForPage(view, 'admin-entra-federation-add')
    expect(await view.evaluate(sourceAnchorField)).toEqual({
      value: 'legacy_anchor',
      readOnly: true,
    })
    await setInputValue(view, '#entra_domain', 'immutable-second.example.test')
    await clickButtonByText(view, adminEntraFederationDictionary.ja.save)
    await waitForPage(view, 'admin-entra-federation-domain')
    const profile = await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      return (await api.getEntraFederationDomain(${JSON.stringify(legacyApplicationID)}, 'immutable-second.example.test')).profile
    })()`)
    expect(profile).toMatchObject({ source_anchor_attribute: 'legacy_anchor' })
    expect((profile as { domains: unknown[] }).domains).toHaveLength(2)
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
}, 60_000)

//spec:covers REQ-WSFEDERATION-001: 実際の利用者の欠損と不正値による拒否で、件数、対象ユーザー、保存先と修復手順を示し、入力を保つこと。
test('ImmutableID の欠損と不正値を対象ユーザーから修復できるように案内する', async () => {
  const view = await openWebView({ width: 1280, height: 1400 })
  let userID: string | undefined
  try {
    const applicationID = await openAddPage(view)
    userID = (await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      return (await api.createAdminUser(account.csrf_token, {
        preferred_username: 'missing@immutable-missing.example.test',
        password: 'Immutable-test-90233!', email_verified: false, roles: [],
      })).id
    })()`)) as string
    await setInputValue(view, '#entra_domain', 'immutable-missing.example.test')
    await clickButtonByText(view, adminEntraFederationDictionary.ja.save)
    await waitForText(
      view,
      adminEntraFederationDictionary.ja.sourceAnchorMissingError.replace('{count}', '1'),
    )
    const missingAlert = await view.evaluate(
      `document.querySelector('[role="alert"]')?.textContent ?? ''`,
    )
    expect(missingAlert).toContain('missing@immutable-missing.example.test')
    expect(missingAlert).toContain('on_premises_immutable_id')
    expect(missingAlert).toContain('ldap.attributes')
    expect(missingAlert).toContain(adminDirectoryConnectorsDictionary.ja.modeFull)
    expect(await view.evaluate(`document.querySelector('#entra_domain').value`)).toBe(
      'immutable-missing.example.test',
    )
    await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      await api.updateAdminUser(account.csrf_token, ${JSON.stringify(userID)}, {
        attributes: { on_premises_immutable_id: { type: 'string', string: 'invalid@anchor' } },
      })
    })()`)
    await clickButtonByText(view, adminEntraFederationDictionary.ja.save)
    await waitForText(view, 'sourceAnchor を ImmutableID として使えないユーザーが 1 人います。')
    const invalidAlert = await view.evaluate(
      `document.querySelector('[role="alert"]')?.textContent ?? ''`,
    )
    expect(invalidAlert).toContain('missing@immutable-missing.example.test')
    expect(invalidAlert).toContain('on_premises_immutable_id')
    expect(invalidAlert).toContain('Entra の実値と比較')
    expect(
      await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      return (await api.listEntraFederationDomains(${JSON.stringify(applicationID)})).domains.length
    })()`),
    ).toBe(0)
  } finally {
    try {
      await cleanUpEntra(view)
      if (userID !== undefined) {
        await view.evaluate(`(async () => {
          const api = await import('/src/api.ts')
          const account = await api.request('/api/auth/account')
          await api.deleteAdminUser(account.csrf_token, ${JSON.stringify(userID)})
        })()`)
      }
    } finally {
      view.close()
    }
  }
}, 60_000)

//spec:covers REQ-SYSTEM-011: 正式な Entra の追加画面から送った構成の拒否を、日本語の辞書で表示すること。
//spec:covers REQ-WSFEDERATION-001: 定義のない sourceAnchor 属性の構成を拒否し、属性の設定を直す案内を表示すること。
test('Entra configuration displays a localized sourceAnchor refusal', async () => {
  const view = await openWebView({ width: 1280, height: 1200 })
  try {
    await openAddPage(view)
    await setInputValue(view, '#entra_domain', 'contoso.com')
    await view.evaluate(`document.querySelector('summary').click()`)
    await clickButtonByText(view, adminEntraFederationDictionary.ja.sourceAnchorChange)
    await setInputValue(view, '#entra_source_anchor', 'undefined_source_anchor')
    await clickButtonByText(view, adminEntraFederationDictionary.ja.save)
    await waitForText(view, adminEntraFederationDictionary.ja.sourceAnchorNotUniqueError)
    const alert = await view.evaluate(`document.querySelector('[role="alert"]')?.textContent ?? ''`)
    expect(alert).toBe(adminEntraFederationDictionary.ja.sourceAnchorNotUniqueError)
  } finally {
    try {
      await cleanUpEntra(view)
    } finally {
      view.close()
    }
  }
}, 60_000)

//spec:covers REQ-WSFEDERATION-001: 正式な追加画面が構成 API と署名器につながり、保存後のドメインの詳細が、実際の署名証明書で作成と更新を行う設定用スクリプトと制限の日本語を表示すること。
test('Entra configuration displays Graph commands with the real signing certificate', async () => {
  const view = await openWebView({ width: 1280, height: 1200 })
  let originalAttributes: string | undefined
  try {
    const applicationID = await openAddPage(view)
    originalAttributes = (await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      const schema = await api.getTenantUserAttributeSchema()
      const rps = await api.listWsFedRelyingParties()
      if (rps.some(rp => rp.entra_profile?.domains?.length)) throw new Error('Entra fixture already exists')
      await api.updateTenantUserAttributeSchema(account.csrf_token, [...schema.attributes, {
        key: 'entra_graph_anchor', type: 'string', multi_valued: false, required: false,
        editable_by_user: false, unique: true, visibility: 'admin_readable', pii: false,
      }])
      await api.request('/api/admin/v1/keys/rotate', {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': account.csrf_token },
        body: JSON.stringify({ usage: 'xml_federation_signing', action: 'prepare' }),
      })
      return JSON.stringify(schema.attributes)
    })()`)) as string
    await setInputValue(view, '#entra_domain', 'entra-graph.example.test')
    await view.evaluate(`document.querySelector('summary').click()`)
    await clickButtonByText(view, adminEntraFederationDictionary.ja.sourceAnchorChange)
    await setInputValue(view, '#entra_source_anchor', 'entra_graph_anchor')
    await clickButtonByText(view, adminEntraFederationDictionary.ja.save)
    await waitForPage(view, 'admin-entra-federation-domain')
    await waitForText(view, 'New-MgDomainFederationConfiguration')
    const scripts = (
      (await view.evaluate(
        `Array.from(document.querySelectorAll('pre code'), node => node.textContent)`,
      )) as string[]
    ).filter((script) => script.includes('New-MgDomainFederationConfiguration'))
    // 画面は設定用スクリプトだけで作成と更新を示し、単発コマンドを別に並べない。
    expect(scripts).toHaveLength(1)
    const [apply] = scripts
    expect(apply).toContain(
      "New-MgDomainFederationConfiguration -DomainId 'entra-graph.example.test'",
    )
    expect(apply).toContain(
      "Update-MgDomainFederationConfiguration -DomainId 'entra-graph.example.test'",
    )
    expect(apply).toContain('Get-MgDomainFederationConfiguration')
    // 作成と更新のそれぞれが同じ設定値と実際の署名証明書を渡す。
    const commands = apply
      .split('\n')
      .map((line) => line.trim())
      .filter((line) => /^(New|Update)-MgDomainFederationConfiguration /.test(line))
    expect(commands).toHaveLength(2)
    for (const command of commands) {
      expect(command).toContain("-PreferredAuthenticationProtocol 'wsFed'")
      expect(command).toContain("-FederatedIdpMfaBehavior 'acceptIfMfaDoneByFederatedIdp'")
      expect(command).toContain(`/realms/default/wsfed/entra/${applicationID}?wa=wsignout1.0'`)
      expect(command).toMatch(/-SigningCertificate '[A-Za-z0-9+/=]{500,}'/)
      expect(command).toMatch(/-NextSigningCertificate '[A-Za-z0-9+/=]{500,}'/)
    }
    for (const label of ['コピー: 設定用スクリプト', 'コピー: 確認専用スクリプト']) {
      expect(
        await view.evaluate(`Boolean(document.querySelector('button[aria-label="${label}"]'))`),
      ).toBe(true)
    }
    await waitForText(view, adminEntraFederationDictionary.ja.hybridJoinNotProvidedNotice)
    await waitForText(
      view,
      'Windows 10 1803 以降の端末は、Microsoft Entra Connect がコンピューターを同期した後に登録されます。',
    )
    expect(
      await view.evaluate(`document.body.textContent.includes('hybrid_join_not_supported')`),
    ).toBe(false)
  } finally {
    try {
      if (originalAttributes !== undefined) {
        await view.evaluate(`(async () => {
          const api = await import('/src/api.ts')
          const account = await api.request('/api/auth/account')
          ${removeEntraFederationInPage}
          const keys = await api.request('/api/admin/v1/keys?usage=xml_federation_signing')
          for (const key of keys.keys.filter(key => key.prepared)) {
            await api.request('/api/admin/v1/keys/' + encodeURIComponent(key.kid) + '/disable?usage=xml_federation_signing', {
              method: 'POST', headers: { 'X-CSRF-Token': account.csrf_token },
            })
          }
          await api.updateTenantUserAttributeSchema(account.csrf_token, ${originalAttributes})
        })()`)
      }
    } finally {
      view.close()
    }
  }
}, 60_000)
