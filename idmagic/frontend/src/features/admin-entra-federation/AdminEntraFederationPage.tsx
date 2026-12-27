import type { EntraDomainFederation, ListEntraFederationDomainsHttpResponse } from '../../types'
import { IconArrowLeft, IconKey, IconPlus, IconWorldShare } from '@tabler/icons-react'
import { type FormEvent, useMemo, useState } from 'react'
import {
  AuthenticationAPIError,
  configureEntraFederation,
  registerMicrosoft365Application,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { FieldError } from '../../components/FieldError'
import {
  formSchema,
  optionalText,
  optionalUrl,
  requiredText,
  rule,
  useFormValidation,
} from '../../lib/form'
import { Alert } from '../../components/ui/alert'
import { Toast } from '../../components/ui/toast'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { useDictionary, useLocale } from '../../lib/i18n'
import { localizedErrorMessage } from '../../lib/i18n/errorMessage'
import type { Locale } from '../../lib/i18n/locale'
import { newURL } from '../admin-applications/AdminApplicationsShared'
import {
  adminEntraFederationDictionary,
  type AdminEntraFederationDictionary,
} from './AdminEntraFederationPage.i18n'
import { EntraVerificationStatusBadge } from './EntraVerificationStatusBadge'
import { EntraImmutableIdGuide } from './EntraImmutableIdGuide'
import {
  entraDomainAddURL,
  entraDomainURL,
  microsoft365ApplicationURL,
  microsoft365AssignmentsURL,
  returnToEntraDomain,
  takeMicrosoft365ApplicationNotice,
} from './entraNavigation'
import { xmlFederationKeyURL } from '../admin-keys/xmlFederationNavigation'

// Entra のドメインフェデレーションは Microsoft Entra ID のアプリが所有する。Entra はどのテナントからも同じ
// realm で要求するので、Entra のテナントごとにアプリを一つ登録し、ドメインはそのアプリの下で追加する。
// 保存しただけのドメインを反映済みとして見せないため、状態は管理者が取り込んだ照合の結果だけから示す。

// UnassignedEntraWarning は、割り当てのないアプリのドメインを Entra に適用すると全員が締め出されることを
// 警告し、割り当ての節へ導く。登録では割り当てを求めないので、適用の手順を示す画面がこの危険を示す。
export function UnassignedEntraWarning({ applicationID }: { applicationID: string }) {
  const t = useDictionary(adminEntraFederationDictionary)
  return (
    <div
      role="status"
      data-testid="entra-unassigned-warning"
      className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-amber-300 bg-amber-50 p-3.5 text-sm text-amber-950"
    >
      <span className="min-w-0 flex-1">{t.unassignedWarning}</span>
      <Button
        variant="outline"
        nativeButton={false}
        render={<a href={microsoft365AssignmentsURL(applicationID)} />}
      >
        {t.openAssignments}
      </Button>
    </div>
  )
}

// Microsoft365Federation は、Microsoft Entra ID のアプリの詳細に置く連携の節である。Entra のテナント ID と、
// 連携したドメインごとの確認の状態を示し、ドメインの追加と詳細、署名鍵の管理へ移る。確認の状態は取り込んだ
// 照合の結果からしか変わらないので、再取得の操作は置かない。
export function Microsoft365Federation({
  applicationID,
  federation,
  assigned,
}: {
  applicationID: string
  federation: ListEntraFederationDomainsHttpResponse
  // assigned は、アプリに割り当てが一つ以上あるかである。
  assigned: boolean
}) {
  const t = useDictionary(adminEntraFederationDictionary)
  const [notice, setNotice] = useState(() => takeMicrosoft365ApplicationNotice(applicationID))

  return (
    <Card className="grid gap-3 p-4" data-testid="microsoft-365-federation">
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h2 className="text-sm font-semibold text-slate-950">{t.microsoft365Heading}</h2>
          <p className="text-xs text-slate-600">{t.microsoft365Description}</p>
          <p className="text-xs text-slate-500">{t.protocolReasonNotice}</p>
        </div>
        <Button nativeButton={false} render={<a href={entraDomainAddURL(applicationID)} />}>
          <IconPlus size={16} aria-hidden="true" />
          {t.addDomainFederation}
        </Button>
      </div>
      {assigned ? null : <UnassignedEntraWarning applicationID={applicationID} />}
      <dl className="grid gap-x-4 gap-y-1 text-xs sm:grid-cols-[max-content_1fr]">
        <dt className="font-semibold text-slate-800">{t.entraTenantIdLabel}</dt>
        <dd className="font-mono text-slate-600">{federation.entra_tenant_id}</dd>
        <dt className="font-semibold text-slate-800">{t.signingKeyLabel}</dt>
        <dd className="text-slate-600">
          {t.signingKeyHint}{' '}
          <a
            className="inline-flex items-center gap-1 font-semibold text-accent-foreground hover:underline"
            href={xmlFederationKeyURL()}
          >
            <IconKey size={14} aria-hidden="true" />
            {t.rolloverSigningKey}
          </a>
        </dd>
      </dl>
      {federation.domains.length === 0 ? (
        <p className="text-sm text-slate-500">{t.noFederationsNotice}</p>
      ) : (
        <ul className="grid gap-1.5">
          {federation.domains.map((federated) => (
            <li
              key={federated.domain}
              className="flex min-w-0 flex-wrap items-center gap-x-2 text-xs"
              data-domain={federated.domain}
            >
              <IconWorldShare size={16} className="shrink-0 text-blue-600" aria-hidden="true" />
              <a
                className="font-semibold text-accent-foreground hover:underline"
                href={entraDomainURL(applicationID, federated.domain)}
                aria-label={t.viewDomainDetail.replace('{domain}', federated.domain)}
              >
                {federated.domain}
              </a>
              <EntraVerificationStatusBadge status={federated.verification.status} />
            </li>
          ))}
        </ul>
      )}
    </Card>
  )
}

// 規則は admin_entra_handler.go の configureEntraRequest.validate に従う。domain は URL ではない
// DNS 名、source anchor の属性は必須、reply URL はスキームとホストを持つ絶対 URL である。
function entraSchema(domainNotUrl: string) {
  return formSchema({
    domain: rule(requiredText(), (value) =>
      value.includes('://') ? { kind: 'message', text: domainNotUrl } : undefined,
    ),
    issuer: optionalText(),
    sourceAnchor: requiredText(),
    replyURL: optionalUrl(),
  })
}

type EntraFormInitial = {
  domain: string
  issuer: string
  sourceAnchor: string
  replyURL: string
}

const ADD_INITIAL: EntraFormInitial = {
  domain: '',
  issuer: '',
  sourceAnchor: 'on_premises_immutable_id',
  replyURL: 'https://login.microsoftonline.com/login.srf',
}

// EntraFederationForm は追加と編集の共通のフォームである。保存に成功したらドメインの詳細へ移り、
// 失敗したら入力を残して近くに Alert を出す。
function EntraFederationForm({
  csrfToken,
  applicationID,
  initial,
  lockDomain,
  cancelHref,
}: {
  csrfToken: string
  applicationID: string
  initial: EntraFormInitial
  lockDomain: boolean
  cancelHref: string
}) {
  const [domain, setDomain] = useState(initial.domain)
  const [issuer, setIssuer] = useState(initial.issuer)
  const [sourceAnchor, setSourceAnchor] = useState(initial.sourceAnchor)
  const [editingSourceAnchor, setEditingSourceAnchor] = useState(false)
  const [replyURL, setReplyURL] = useState(initial.replyURL)
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const t = useDictionary(adminEntraFederationDictionary)
  const { locale } = useLocale()
  const schema = useMemo(() => entraSchema(t.domainNotUrlError), [t.domainNotUrlError])
  const validation = useFormValidation(schema, { domain, issuer, sourceAnchor, replyURL })

  async function handleConfigure(event: FormEvent) {
    event.preventDefault()
    setError('')
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    setSaving(true)
    try {
      const requestedDomain = data.domain.toLowerCase()
      await configureEntraFederation(csrfToken, applicationID, {
        domain: requestedDomain,
        issuer_uri: data.issuer,
        source_anchor_attribute: data.sourceAnchor,
        reply_url: data.replyURL,
      })
      returnToEntraDomain(
        applicationID,
        requestedDomain,
        t.federationSavedNotice.replace('{domain}', requestedDomain),
      )
    } catch (cause) {
      setSaving(false)
      setError(configureErrorMessage(t, locale, cause, data.sourceAnchor))
    }
  }

  return (
    <>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="grid gap-4 p-4">
        <form className="grid items-start gap-3 sm:grid-cols-2" onSubmit={handleConfigure}>
          <div className="grid gap-1.5 sm:col-span-2">
            <Label htmlFor="entra_domain" required>
              {t.verifiedDomainLabel}
            </Label>
            <Input
              id="entra_domain"
              value={domain}
              placeholder="contoso.com"
              onChange={(e) => setDomain(e.target.value)}
              readOnly={lockDomain}
              required
              {...validation.fieldProps('domain')}
            />
            <FieldError form={validation} name="domain" />
          </div>
          <p className="text-sm text-slate-600 sm:col-span-2">{t.identityCheck}</p>
          <details className="rounded-md border border-slate-200 p-3 sm:col-span-2">
            <summary className="cursor-pointer text-sm font-medium">{t.advancedSettings}</summary>
            <div className="mt-3 grid gap-3">
              <div className="grid gap-1.5">
                <Label htmlFor="entra_issuer">{t.issuerUriLabel}</Label>
                <Input
                  id="entra_issuer"
                  value={issuer}
                  placeholder={
                    domain
                      ? `urn:idmagic:entra:${domain.trim().toLowerCase()}`
                      : t.issuerUriPlaceholder
                  }
                  onChange={(e) => setIssuer(e.target.value)}
                />
                <p className="text-xs text-slate-500">{t.issuerUriHint}</p>
              </div>
              <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="entra_reply">{t.replyUrlLabel}</Label>
                <Input
                  id="entra_reply"
                  type="url"
                  value={replyURL}
                  placeholder="https://login.microsoftonline.com/login.srf"
                  onChange={(e) => setReplyURL(e.target.value)}
                  {...validation.fieldProps('replyURL')}
                />
                <p className="text-xs text-slate-500">{t.replyUrlHint}</p>
                <FieldError form={validation} name="replyURL" />
              </div>
              {/* 保存先を変えると全ドメインの利用者の ImmutableID が変わるため、読み取り専用で示し、
                  明示的な変更の操作の後にだけ編集できるようにする（REQ-WSFEDERATION-001）。 */}
              <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="entra_source_anchor" required>
                  {t.immutableIdStorageLabel}
                </Label>
                <div className="flex gap-2">
                  <Input
                    id="entra_source_anchor"
                    value={sourceAnchor}
                    readOnly={!editingSourceAnchor}
                    className={editingSourceAnchor ? undefined : 'bg-slate-50 text-slate-600'}
                    onChange={(e) => setSourceAnchor(e.target.value)}
                    required
                    {...validation.fieldProps('sourceAnchor')}
                  />
                  {editingSourceAnchor ? null : (
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => setEditingSourceAnchor(true)}
                    >
                      {t.sourceAnchorChange}
                    </Button>
                  )}
                </div>
                <p className="text-xs text-slate-500">
                  {editingSourceAnchor ? t.sourceAnchorAdvancedHint : t.immutableIdStorageHint}
                </p>
                <FieldError form={validation} name="sourceAnchor" />
              </div>
              <EntraImmutableIdGuide className="sm:col-span-2" />
            </div>
          </details>
          <div className="flex gap-2 sm:col-span-2">
            <Button type="submit" disabled={!validation.data || saving}>
              {t.save}
            </Button>
            <Button variant="outline" nativeButton={false} render={<a href={cancelHref} />}>
              {t.cancel}
            </Button>
          </div>
        </form>
      </Card>
    </>
  )
}

function configureErrorMessage(
  t: AdminEntraFederationDictionary,
  locale: Locale,
  cause: unknown,
  sourceAnchor: string,
): string {
  if (!(cause instanceof AuthenticationAPIError)) return t.federationSaveFailedError
  switch (cause.code) {
    case 'source_anchor_not_unique':
      return t.sourceAnchorNotUniqueError
    case 'source_anchor_editable':
      return t.sourceAnchorEditableError
    case 'source_anchor_missing':
    case 'source_anchor_invalid': {
      const count = cause.body?.user_count
      const users = cause.body?.sample_usernames
      if (
        typeof count !== 'number' ||
        !Array.isArray(users) ||
        !users.every((name) => typeof name === 'string')
      ) {
        return t.federationSaveFailedError
      }
      const message =
        cause.code === 'source_anchor_missing'
          ? t.sourceAnchorMissingError
          : t.sourceAnchorInvalidError
      return `${message.replace('{count}', count.toLocaleString(locale))} ${t.sourceAnchorSampleUsers.replace('{users}', users.join(', '))} ${t.sourceAnchorRepairHint.replace('{attribute}', sourceAnchor)}`
    }
    default:
      return localizedErrorMessage(locale, cause.code, cause.message)
  }
}

// AdminEntraFederationAddPage は、Microsoft Entra ID のアプリにドメインを追加する画面である。保存すると
// 追加したドメインの詳細へ移り、そこで Graph PowerShell の手順と反映の確認を案内する。
export function AdminEntraFederationAddPage({
  csrfToken,
  actorUsername,
  applicationID,
  sourceAnchorAttribute,
}: {
  csrfToken: string
  actorUsername?: string
  applicationID: string
  sourceAnchorAttribute?: string
}) {
  const t = useDictionary(adminEntraFederationDictionary)
  return (
    <AdminShell
      active="applications"
      actorUsername={actorUsername}
      title={t.addPageTitle}
      description={t.addPageDescription}
      actions={
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={microsoft365ApplicationURL(applicationID)} />}
        >
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToMicrosoft365}
        </Button>
      }
    >
      <EntraFederationForm
        csrfToken={csrfToken}
        applicationID={applicationID}
        initial={{
          ...ADD_INITIAL,
          sourceAnchor: sourceAnchorAttribute || ADD_INITIAL.sourceAnchor,
        }}
        lockDomain={false}
        cancelHref={microsoft365ApplicationURL(applicationID)}
      />
    </AdminShell>
  )
}

// AdminEntraFederationEditPage は構成済みのドメインの編集の画面。保存した値で始め、ドメインは変えない。
export function AdminEntraFederationEditPage({
  csrfToken,
  actorUsername,
  applicationID,
  domain,
  sourceAnchorAttribute,
  replyURL,
}: {
  csrfToken: string
  actorUsername?: string
  applicationID: string
  domain: EntraDomainFederation
  sourceAnchorAttribute: string
  replyURL: string
}) {
  const t = useDictionary(adminEntraFederationDictionary)
  return (
    <AdminShell
      active="applications"
      actorUsername={actorUsername}
      title={t.editPageTitle.replace('{domain}', domain.domain)}
      description={t.editPageDescription}
      actions={
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={entraDomainURL(applicationID, domain.domain)} />}
        >
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.viewDomainDetail.replace('{domain}', domain.domain)}
        </Button>
      }
    >
      <EntraFederationForm
        csrfToken={csrfToken}
        applicationID={applicationID}
        initial={{
          domain: domain.domain,
          issuer: domain.issuer_uri,
          sourceAnchor: sourceAnchorAttribute,
          replyURL,
        }}
        lockDomain
        cancelHref={entraDomainURL(applicationID, domain.domain)}
      />
    </AdminShell>
  )
}

const ENTRA_TENANT_ID =
  /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/

// 規則は microsoft365.go の登録の検査に従う。Entra のテナント ID は GUID である。
function registrationSchema(tenantIdInvalid: string) {
  return formSchema({
    entraTenantID: rule(requiredText(), (value) =>
      ENTRA_TENANT_ID.test(value) ? undefined : { kind: 'message', text: tenantIdInvalid },
    ),
  })
}

// AdminMicrosoft365RegisterPage は、Entra のテナントに対応する Microsoft Entra ID のアプリを登録する画面で
// ある。Entra のテナント ID だけで登録し、登録したアプリの詳細へ移る。割り当てとドメインはアプリの詳細で
// 扱う。登録の時点ではドメインがなく誰のサインインも変わらないので、ここでは割り当てを求めない
// （REQ-APPLICATION-019）。利用者とグループを全件読み込まないので、大きなテナントでも開ける。
export function AdminMicrosoft365RegisterPage({
  csrfToken,
  actorUsername,
}: {
  csrfToken: string
  actorUsername?: string
}) {
  const t = useDictionary(adminEntraFederationDictionary)
  const { locale } = useLocale()
  const [entraTenantID, setEntraTenantID] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const schema = useMemo(
    () => registrationSchema(t.entraTenantIdInvalidError),
    [t.entraTenantIdInvalidError],
  )
  const validation = useFormValidation(schema, { entraTenantID })

  async function register(event: FormEvent) {
    event.preventDefault()
    setError('')
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    setBusy(true)
    try {
      const result = await registerMicrosoft365Application(
        csrfToken,
        data.entraTenantID.toLowerCase(),
      )
      window.location.assign(microsoft365ApplicationURL(result.application_id))
    } catch (cause) {
      setBusy(false)
      setError(registrationError(t, locale, cause))
    }
  }

  return (
    <AdminShell
      active="applications"
      actorUsername={actorUsername}
      title={t.registerPageTitle}
      description={t.registerPageDescription}
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="grid gap-4 p-4">
        <form onSubmit={register} className="grid gap-3">
          <div className="grid gap-1.5">
            <Label htmlFor="entra_tenant_id" required>
              {t.entraTenantIdLabel}
            </Label>
            <Input
              id="entra_tenant_id"
              value={entraTenantID}
              placeholder="00000000-0000-0000-0000-000000000000"
              onChange={(e) => setEntraTenantID(e.target.value.trim())}
              required
              {...validation.fieldProps('entraTenantID')}
            />
            <p className="text-xs text-slate-500">{t.entraTenantIdHint}</p>
            <FieldError form={validation} name="entraTenantID" />
          </div>
          <p className="text-sm text-slate-600">{t.registrationHint}</p>
          <div className="flex gap-2">
            <Button type="submit" disabled={busy || !validation.data}>
              {t.confirmRegistration}
            </Button>
            <Button variant="outline" nativeButton={false} render={<a href={newURL()} />}>
              {t.cancel}
            </Button>
          </div>
        </form>
      </Card>
    </AdminShell>
  )
}

function registrationError(t: AdminEntraFederationDictionary, locale: Locale, cause: unknown) {
  if (!(cause instanceof AuthenticationAPIError)) return t.registrationFailed
  if (cause.code === 'entra_tenant_in_use') return t.entraTenantInUseError
  return localizedErrorMessage(locale, cause.code, cause.message)
}
