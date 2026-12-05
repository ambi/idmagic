import { IconArrowLeft, IconKey, IconPlus, IconWorldShare } from '@tabler/icons-react'
import { type FormEvent, useMemo, useState } from 'react'
import {
  AuthenticationAPIError,
  configureEntraFederation,
  type EntraFederationDomains,
  listEntraFederationDomains,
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
import type { AdminGroup, AdminUser, EntraDomainFederation, SignInRule } from '../../types'
import { adminApplicationsDictionary } from '../admin-applications/AdminApplicationsPage.i18n'
import { newURL, summarizeSignInRule } from '../admin-applications/AdminApplicationsShared'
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
  returnToEntraDomain,
  takeMicrosoft365ApplicationNotice,
} from './entraNavigation'
import { xmlFederationKeyURL } from '../admin-keys/xmlFederationNavigation'

// Entra のドメインフェデレーションは Microsoft 365 のアプリが所有する。Entra はどのテナントからも同じ
// realm で要求するので、Entra のテナントごとにアプリを一つ登録し、ドメインはそのアプリの下で追加する。
// 保存しただけのドメインを反映済みとして見せないため、状態は管理者が取り込んだ照合の結果だけから示す。

// Microsoft365Federation は、Microsoft 365 のアプリの詳細に置く連携の節である。Entra のテナント ID と、
// 連携したドメインごとの確認の状態を示し、ドメインの追加と詳細、署名鍵の管理へ移る。
export function Microsoft365Federation({
  applicationID,
  federation,
}: {
  applicationID: string
  federation: EntraFederationDomains
}) {
  const t = useDictionary(adminEntraFederationDictionary)
  const [current, setCurrent] = useState(federation)
  const [notice, setNotice] = useState(() => takeMicrosoft365ApplicationNotice(applicationID))
  const [error, setError] = useState('')

  async function refresh() {
    setError('')
    try {
      setCurrent(await listEntraFederationDomains(applicationID))
    } catch {
      setError(t.refreshFailedError)
    }
  }

  return (
    <Card className="grid gap-3 p-4" data-testid="microsoft-365-federation">
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h2 className="text-sm font-semibold text-slate-950">{t.microsoft365Heading}</h2>
          <p className="text-xs text-slate-600">{t.microsoft365Description}</p>
          <p className="text-xs text-slate-500">{t.protocolReasonNotice}</p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" onClick={() => void refresh()}>
            {t.refresh}
          </Button>
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={xmlFederationKeyURL()} />}
          >
            <IconKey size={16} aria-hidden="true" />
            {t.rolloverSigningKey}
          </Button>
          <Button nativeButton={false} render={<a href={entraDomainAddURL(applicationID)} />}>
            <IconPlus size={16} aria-hidden="true" />
            {t.addDomainFederation}
          </Button>
        </div>
      </div>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <dl className="grid gap-1 text-xs">
        <dt className="font-semibold text-slate-800">{t.entraTenantIdLabel}</dt>
        <dd className="font-mono text-slate-600">{current.entra_tenant_id}</dd>
      </dl>
      {current.domains.length === 0 ? (
        <p className="text-sm text-slate-500">{t.noFederationsNotice}</p>
      ) : (
        <ul className="grid gap-1.5">
          {current.domains.map((federated) => (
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
        <form className="grid gap-3 sm:grid-cols-2" onSubmit={handleConfigure}>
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

// AdminEntraFederationAddPage は、Microsoft 365 のアプリにドメインを追加する画面である。保存すると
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

type Subject = { type: 'user' | 'group'; id: string; name: string }

const ENTRA_TENANT_ID =
  /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/

// 規則は microsoft365.go の登録の検査に従う。Entra のテナント ID は GUID で、割り当ては一つ以上である。
function registrationSchema(tenantIdInvalid: string) {
  return formSchema({
    entraTenantID: rule(requiredText(), (value) =>
      ENTRA_TENANT_ID.test(value) ? undefined : { kind: 'message', text: tenantIdInvalid },
    ),
  })
}

// AdminMicrosoft365RegisterPage は、Entra のテナントに対応する Microsoft 365 のアプリを登録する画面で
// ある。最初の割り当てと、適用されるテナントのデフォルトのサインインポリシーを確かめてから登録し、
// 登録したアプリの詳細へ移る。ドメインはアプリの詳細で追加する。
export function AdminMicrosoft365RegisterPage({
  csrfToken,
  actorUsername,
  users,
  groups,
  rules,
}: {
  csrfToken: string
  actorUsername?: string
  users: AdminUser[]
  groups: AdminGroup[]
  rules: SignInRule[]
}) {
  const t = useDictionary(adminEntraFederationDictionary)
  const applications = useDictionary(adminApplicationsDictionary)
  const { locale } = useLocale()
  const [entraTenantID, setEntraTenantID] = useState('')
  const [selected, setSelected] = useState<Subject[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const schema = useMemo(
    () => registrationSchema(t.entraTenantIdInvalidError),
    [t.entraTenantIdInvalidError],
  )
  const validation = useFormValidation(schema, { entraTenantID })
  const subjects: Subject[] = [
    ...users.map((user): Subject => ({ type: 'user', id: user.id, name: user.preferred_username })),
    ...groups.map((group): Subject => ({ type: 'group', id: group.id, name: group.name })),
  ]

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
        selected.map((subject) => ({ subject_type: subject.type, subject_id: subject.id })),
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
          <h3 className="text-sm font-medium">{t.defaultPolicy}</h3>
          {rules.length > 0 ? (
            <ul className="list-disc pl-5 text-sm">
              {rules.map((signInRule) => (
                <li key={signInRule.rule_id}>{summarizeSignInRule(signInRule, applications)}</li>
              ))}
            </ul>
          ) : (
            <p className="text-sm">{t.noPolicyRules}</p>
          )}
          <p className="text-sm">{t.activeSignInPolicyHint}</p>
          <label className="grid gap-1 text-sm">
            {applications.targetFieldLabel}
            <select
              value=""
              className="rounded-md border border-slate-300 bg-white p-2"
              onChange={(event) => {
                const subject = subjects.find(
                  (candidate) => subjectKey(candidate) === event.target.value,
                )
                if (subject) setSelected([...selected, subject])
              }}
            >
              <option value="">{applications.selectPlaceholder}</option>
              {subjects
                .filter(
                  (candidate) => !selected.some((s) => subjectKey(s) === subjectKey(candidate)),
                )
                .map((subject) => (
                  <option key={subjectKey(subject)} value={subjectKey(subject)}>
                    {subject.name}
                  </option>
                ))}
            </select>
          </label>
          <ul className="grid gap-1">
            {selected.map((subject) => (
              <li
                key={subjectKey(subject)}
                className="flex items-center justify-between gap-4 text-sm"
              >
                {subject.name}
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setSelected(selected.filter((item) => item !== subject))}
                >
                  {t.removeInitialAssignment}
                </Button>
              </li>
            ))}
          </ul>
          <p className="text-sm">{t.registrationImpact}</p>
          <p className="text-sm text-slate-600">{t.registrationHint}</p>
          <div className="flex gap-2">
            <Button type="submit" disabled={busy || selected.length === 0 || !validation.data}>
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

function subjectKey(subject: Subject) {
  return `${subject.type}:${subject.id}`
}
