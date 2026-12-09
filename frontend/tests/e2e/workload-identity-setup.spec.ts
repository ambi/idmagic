import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  clickLinkByText,
  navigateAndLogin,
  openWebView,
  setInputValue,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

//spec:covers REQ-WORKLOADIDENTITY-014, REQ-WORKLOADIDENTITY-016: ブラウザーから設定を作り、試行と編集の結果を実 API で読み戻す。
test('workload identity setup previews and edits bindings', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
  try {
    const suffix = String(Date.now())
    await navigateAndLogin(view, '/realms/default/admin/agents/new', 'admin-agent-create')
    await setInputValue(view, '#agent-name', `Workload agent ${suffix}`)
    await view.evaluate(
      `document.querySelector('input[name="auth-method"][value="later"]').click()`,
    )
    await clickButtonByText(view, 'Register')
    await waitForPage(view, 'admin-agent-detail')
    const credentialsURL = String(await view.evaluate('window.location.pathname')) + '/credentials'
    await view.navigate(`${uiOrigin}/realms/default/admin/workload-identity/new`)
    await waitForPage(view, 'admin-workload-trust-bundle-create')
    await setInputValue(view, '#name', `Workload ${suffix}`)
    await setInputValue(view, '#issuer', 'https://127.0.0.1')
    await clickButtonByText(view, 'Fetch issuer metadata')
    await waitForText(
      view,
      'Could not fetch issuer metadata. Check the URL or enter the settings manually.',
    )
    await setInputValue(view, '#issuer', `https://issuer-${suffix}.example`)
    await setInputValue(view, '#trust_domain', 'example.org')
    await setInputValue(view, '#jwks_uri', 'https://keys.example/jwks')
    await setInputValue(view, '#accepted_audiences', 'idmagic')
    await clickButtonByText(view, 'Register')
    await waitForText(view, `Workload ${suffix}`)
    await clickLinkByText(view, 'Details')
    await waitForPage(view, 'admin-workload-trust-bundle-detail')
    const bundleURL = String(await view.evaluate('window.location.pathname'))
    const bundleID = bundleURL.split('/').at(-1)!
    await view.navigate(`${uiOrigin}${credentialsURL}`)
    await waitForPage(view, 'admin-agent-credentials')
    await waitForText(view, 'Trust bundle for the binding')
    await setSelectValue(view, '#workload-binding-bundle', bundleID)
    await waitForText(view, 'This agent has no OAuth2Client binding and cannot exchange tokens.')
    await setInputValue(view, '#subject_pattern', `ns/${suffix}/*`)
    await clickButtonByText(view, 'Add binding')
    await waitForText(view, 'The binding has been created.')
    await setInputValue(view, '#sample_subject', `ns/${suffix}/worker`)
    await clickButtonByText(view, 'Try pattern')
    await waitForText(view, 'One binding matches.')
    await view.evaluate(
      `document.querySelector('button[aria-label="Edit: ns/${suffix}/*"]').click()`,
    )
    expect(await view.evaluate(`document.querySelector('#subject_pattern').value`)).toBe(
      `ns/${suffix}/*`,
    )
    await setInputValue(view, '#subject_pattern', `updated/${suffix}/*`)
    await clickButtonByText(view, 'Update')
    await waitForText(view, 'Binding updated.')
    await waitForText(view, `updated/${suffix}/*`)
    await setInputValue(view, '#sample_subject', `ns/${suffix}/worker`)
    await clickButtonByText(view, 'Try pattern')
    await waitForText(view, 'No bindings match.')
    await setInputValue(view, '#sample_subject', `updated/${suffix}/worker`)
    await clickButtonByText(view, 'Try pattern')
    await waitForText(view, 'One binding matches.')
    await view.navigate(`${uiOrigin}${bundleURL}`)
    await waitForPage(view, 'admin-workload-trust-bundle-detail')
    await waitForText(view, `updated/${suffix}/*`)
    await clickLinkByText(view, `Workload agent ${suffix}`)
    await waitForPage(view, 'admin-agent-credentials')
  } finally {
    view.close()
  }
}, 90_000)

//spec:covers REQ-IDMANAGEMENT-104: Agent の資格情報の画面から SPIFFE の発行者を登録し、spiffe_jwt のクライアントと関連付けまでを実 API で作る。
test('workload attestation credential is created from the agent credentials page', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
  try {
    const suffix = String(Date.now())
    await navigateAndLogin(view, '/realms/default/admin/agents/new', 'admin-agent-create')
    await setInputValue(view, '#agent-name', `SPIFFE agent ${suffix}`)
    await view.evaluate(
      `document.querySelector('input[name="auth-method"][value="later"]').click()`,
    )
    await clickButtonByText(view, 'Register')
    await waitForPage(view, 'admin-agent-detail')
    const credentialsURL = String(await view.evaluate('window.location.pathname')) + '/credentials'
    await view.navigate(`${uiOrigin}${credentialsURL}`)
    await waitForPage(view, 'admin-agent-credentials')
    await view.evaluate(
      `document.querySelector('input[name="credential-kind"][value="workload"]').click()`,
    )
    await view.evaluate(
      `document.querySelector('input[name="workload-bundle-source"][value="new"]').click()`,
    )
    await setInputValue(view, '#name', `SPIRE ${suffix}`)
    await setInputValue(view, '#trust_domain', `td-${suffix}.example`)
    await setInputValue(view, '#jwks_uri', 'https://spire.example/keys')
    await setInputValue(view, '#accepted_audiences', 'idmagic')
    await setInputValue(view, '#workload-credential-pattern', `spiffe://td-${suffix}.example/agent`)
    await clickButtonByText(view, 'Create and bind')
    await waitForText(view, 'The agent can now authenticate with a workload attestation.')
    await waitForText(view, `spiffe://td-${suffix}.example/agent`)
    await waitForText(view, `SPIRE ${suffix}`)
  } finally {
    view.close()
  }
}, 90_000)
