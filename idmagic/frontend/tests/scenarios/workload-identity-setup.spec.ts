import { adminAgentsDictionary } from '../../src/features/admin-agents/AdminAgentsPage.i18n'
import { workloadBindingDictionary } from '../../src/features/admin-agents/workloadBinding.i18n'
import { adminWorkloadIdentityDictionary } from '../../src/features/admin-workload-identity/AdminWorkloadIdentityPage.i18n'
import { oidcCredentialDictionary } from '../../src/features/admin-agents/oidcCredential.i18n'
import { spiffeCredentialDictionary } from '../../src/features/admin-agents/spiffeCredential.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  clickLinkByText,
  navigateAndLogin,
  openPage,
  setInputValue,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

//spec:covers REQ-WORKLOADIDENTITY-014, REQ-WORKLOADIDENTITY-016: ブラウザーから設定を作り、試行と編集の結果を実 API で読み戻す。
test('workload identity setup previews and edits bindings', async () => {
  const view = await openPage()
  try {
    const suffix = String(Date.now())
    await navigateAndLogin(view, '/realms/default/admin/agents/new', 'admin-agent-create')
    await setInputValue(view, '#agent-name', `Workload agent ${suffix}`)
    await view.evaluate(
      `document.querySelector('input[name="auth-method"][value="later"]').click()`,
    )
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForPage(view, 'admin-agent-detail')
    const credentialsURL = String(await view.evaluate('window.location.pathname')) + '/credentials'
    await view.navigate(`${uiOrigin}/realms/default/admin/workload-identity/new`)
    await waitForPage(view, 'admin-workload-trust-bundle-create')
    await setInputValue(view, '#name', `Workload ${suffix}`)
    await setInputValue(view, '#issuer', 'https://127.0.0.1')
    await clickButtonByText(view, adminWorkloadIdentityDictionary.en.fetchIssuerMetadata)
    await waitForText(view, adminWorkloadIdentityDictionary.en.issuerMetadataFailed)
    await setInputValue(view, '#issuer', `https://issuer-${suffix}.example`)
    await setInputValue(view, '#trust_domain', 'example.org')
    await setInputValue(view, '#jwks_uri', 'https://keys.example/jwks')
    await setInputValue(view, '#accepted_audiences', 'idmagic')
    await view.evaluate(
      `document.querySelector('input[aria-describedby="include_subject_help"]').click()`,
    )
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForText(view, `Workload ${suffix}`)
    await clickLinkByText(view, adminWorkloadIdentityDictionary.en.detail)
    await waitForPage(view, 'admin-workload-trust-bundle-detail')
    await waitForText(view, adminWorkloadIdentityDictionary.en.includeSubjectOn)
    const bundleURL = String(await view.evaluate('window.location.pathname'))
    const bundleID = bundleURL.split('/').at(-1)!
    await view.navigate(`${uiOrigin}${credentialsURL}`)
    await waitForPage(view, 'admin-agent-credentials')
    await waitForText(view, workloadBindingDictionary.en.bindingBundleLabel)
    await setSelectValue(view, '#workload-binding-bundle', bundleID)
    await waitForText(view, workloadBindingDictionary.en.unboundAgentHelp)
    await setInputValue(view, '#subject_pattern', `ns/${suffix}/*`)
    await clickButtonByText(view, workloadBindingDictionary.en.addBinding)
    await waitForText(view, workloadBindingDictionary.en.bindingCreatedNotice)
    await setInputValue(view, '#sample_subject', `ns/${suffix}/worker`)
    await clickButtonByText(view, workloadBindingDictionary.en.previewPattern)
    await waitForText(view, workloadBindingDictionary.en.previewOne)
    await view.evaluate(
      `document.querySelector('button[aria-label="Edit: ns/${suffix}/*"]').click()`,
    )
    expect(await view.evaluate(`document.querySelector('#subject_pattern').value`)).toBe(
      `ns/${suffix}/*`,
    )
    await setInputValue(view, '#subject_pattern', `updated/${suffix}/*`)
    await clickButtonByText(view, workloadBindingDictionary.en.update)
    await waitForText(view, workloadBindingDictionary.en.bindingUpdatedNotice)
    await waitForText(view, `updated/${suffix}/*`)
    await setInputValue(view, '#sample_subject', `ns/${suffix}/worker`)
    await clickButtonByText(view, workloadBindingDictionary.en.previewPattern)
    await waitForText(view, workloadBindingDictionary.en.previewNone)
    await setInputValue(view, '#sample_subject', `updated/${suffix}/worker`)
    await clickButtonByText(view, workloadBindingDictionary.en.previewPattern)
    await waitForText(view, workloadBindingDictionary.en.previewOne)
    await view.navigate(`${uiOrigin}${bundleURL}`)
    await waitForPage(view, 'admin-workload-trust-bundle-detail')
    await waitForText(view, `updated/${suffix}/*`)
    await clickLinkByText(view, `Workload agent ${suffix}`)
    await waitForPage(view, 'admin-agent-credentials')
  } finally {
    view.close()
  }
}, 90_000)

//spec:covers REQ-IDMANAGEMENT-104: SPIFFE のワークロード ID 連携先を登録してから、Agent の資格情報の画面で SPIFFE ID を入力し、spiffe_jwt のクライアントと関連付けまでを実 API で作る。
test('SPIFFE ID credential is created from the agent credentials page', async () => {
  const view = await openPage()
  try {
    const suffix = String(Date.now())
    const trustDomain = `td-${suffix}.example`
    await navigateAndLogin(view, '/realms/default/admin/agents/new', 'admin-agent-create')
    await setInputValue(view, '#agent-name', `SPIFFE agent ${suffix}`)
    await view.evaluate(
      `document.querySelector('input[name="auth-method"][value="later"]').click()`,
    )
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForPage(view, 'admin-agent-detail')
    const credentialsURL = String(await view.evaluate('window.location.pathname')) + '/credentials'
    await view.navigate(`${uiOrigin}${credentialsURL}`)
    await waitForPage(view, 'admin-agent-credentials')
    await view.evaluate(
      `document.querySelector('input[name="credential-kind"][value="spiffe"]').click()`,
    )
    await setInputValue(view, '#agent-spiffe-id', `spiffe://${trustDomain}/agent`)
    // ワークロード ID 連携先は資格情報の画面では作らず、登録の画面へ案内する。
    await waitForText(
      view,
      `No enabled workload ID issuer exists for trust domain "${trustDomain}". Register one first.`,
    )

    await view.navigate(`${uiOrigin}/realms/default/admin/workload-identity/new`)
    await waitForPage(view, 'admin-workload-trust-bundle-create')
    await setSelectValue(view, '#profile', 'spiffe')
    await setInputValue(view, '#name', `SPIRE ${suffix}`)
    await setInputValue(view, '#trust_domain', trustDomain)
    await setInputValue(view, '#jwks_uri', 'https://spire.example/bundle')
    await setInputValue(view, '#accepted_audiences', 'idmagic')
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForText(view, `SPIRE ${suffix}`)

    await view.navigate(`${uiOrigin}${credentialsURL}`)
    await waitForPage(view, 'admin-agent-credentials')
    await view.evaluate(
      `document.querySelector('input[name="credential-kind"][value="spiffe"]').click()`,
    )
    await setInputValue(view, '#agent-spiffe-id', `spiffe://${trustDomain}/agent`)
    await waitForText(
      view,
      `Trust domain "${trustDomain}" is verified by workload ID issuer "SPIRE ${suffix}".`,
    )
    await clickButtonByText(view, spiffeCredentialDictionary.en.create)
    await waitForText(view, spiffeCredentialDictionary.en.created)
    await waitForText(view, `spiffe://${trustDomain}/agent`)
  } finally {
    view.close()
  }
}, 90_000)

//spec:covers REQ-IDMANAGEMENT-104: OIDC のワークロード ID 連携先を登録してから、Agent の資格情報の画面で連携先と主体のパターンを選び、federated_jwt のクライアントと関連付けまでを実 API で作る。
test('OIDC workload identity credential is created from the agent credentials page', async () => {
  const view = await openPage()
  try {
    const suffix = String(Date.now())
    const subject = `system:serviceaccount:ns-${suffix}:agent`
    await navigateAndLogin(view, '/realms/default/admin/agents/new', 'admin-agent-create')
    await setInputValue(view, '#agent-name', `OIDC agent ${suffix}`)
    await view.evaluate(
      `document.querySelector('input[name="auth-method"][value="later"]').click()`,
    )
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForPage(view, 'admin-agent-detail')
    const credentialsURL = String(await view.evaluate('window.location.pathname')) + '/credentials'

    await view.navigate(`${uiOrigin}/realms/default/admin/workload-identity/new`)
    await waitForPage(view, 'admin-workload-trust-bundle-create')
    await setInputValue(view, '#name', `Kubernetes ${suffix}`)
    await setInputValue(view, '#issuer', `https://k8s-${suffix}.example`)
    await setInputValue(view, '#trust_domain', `k8s-${suffix}`)
    await setInputValue(view, '#jwks_uri', 'https://keys.example/jwks')
    await setInputValue(view, '#accepted_audiences', 'idmagic')
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForText(view, `Kubernetes ${suffix}`)
    await clickLinkByText(view, adminWorkloadIdentityDictionary.en.detail)
    await waitForPage(view, 'admin-workload-trust-bundle-detail')
    const bundleID = String(await view.evaluate('window.location.pathname'))
      .split('/')
      .at(-1)!

    await view.navigate(`${uiOrigin}${credentialsURL}`)
    await waitForPage(view, 'admin-agent-credentials')
    await view.evaluate(
      `document.querySelector('input[name="credential-kind"][value="oidc"]').click()`,
    )
    // 連携先の読み込みが終わってから説明と選択欄を表示する。
    await waitForText(view, oidcCredentialDictionary.en.description)
    await setSelectValue(view, '#agent-oidc-provider', bundleID)
    await waitForText(view, `Verifies tokens issued by https://k8s-${suffix}.example.`)
    await setInputValue(view, '#agent-oidc-subject', subject)
    await clickButtonByText(view, oidcCredentialDictionary.en.create)
    await waitForText(view, oidcCredentialDictionary.en.created)
    await waitForText(view, subject)
  } finally {
    view.close()
  }
}, 90_000)
