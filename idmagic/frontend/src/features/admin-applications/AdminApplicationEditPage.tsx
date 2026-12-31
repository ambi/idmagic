import type {
  AdminApplicationDetailResponse,
  AdminApplicationUpdateRequest,
  ApplicationOidcConfigUpdateRequest,
  ApplicationStatus,
  ClaimMappingRule,
  DirectoryConnector,
  GrantType,
  McpResourceServerResponse,
  RequiredAuthnStrength,
  ResponseType,
  SamlIdentityProviderProfileAdminResponse,
  SignInRule,
  UserAttributeDef,
  WsFedTokenType,
} from '../../types'
import { IconArrowLeft, IconKey, IconTrash, IconUpload, IconWorldShare } from '@tabler/icons-react'
import { type FormEvent, useEffect, useMemo, useRef, useState } from 'react'
import {
  AuthenticationAPIError,
  deleteApplicationIcon,
  updateApplicationSamlConfig,
  updateApplicationWsFedConfig,
  updateAppSignInPolicy,
  updateOidcApplicationSettings,
  uploadApplicationIcon,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import {
  MAX_APPLICATION_ICON_BYTES,
  safeApplicationIconURL,
  validateApplicationIconFile,
} from '../../lib/applicationIcon'
import {
  cidrList,
  formSchema,
  optionalPositiveInteger,
  optionalUrl,
  pemText,
  requiredText,
  requiredUrl,
  scopeText,
  urlList,
  useFormValidation,
  when,
} from '../../lib/form'
import { SignInRiskRuleFields } from '../../components/SignInRiskRuleFields'
import { signInRiskRuleDictionary } from '../../components/SignInRiskRuleFields.i18n'
import { useDictionary } from '../../lib/i18n'
import {
  preservedRules,
  riskRulesFrom,
  riskRulesWeakerThanDefault,
  riskSettingsOf,
  splitSignInRules,
} from '../../lib/signInRisk'
import { LENGTH } from '../../lib/lengthLimits'
import { AssignmentManager } from './AdminApplicationAssignments'
import { CategoryManager } from './AdminApplicationCategories'
import { AdminApplicationSamlFormSection } from './AdminApplicationSamlFormSection'
import { adminApplicationsDictionary } from './AdminApplicationsPage.i18n'
import { updateAdminApplication } from './applicationApi'
import { microsoft365FederationDictionary } from './Microsoft365Federation.i18n'
import { ENTRA_REALM } from '../../lib/entraNavigation'
import { ProvisioningNavButton } from './AdminApplicationProvisioningShared'
import { ClientSecretRotationPanel } from './ClientSecretRotationPanel'
import {
  appRuleFromInputs,
  ClaimReleaseAttributesPreview,
  ClaimRulesEditor,
  CopyableField,
  DEFAULT_NAMEID_FORMAT,
  DEFAULT_NAMEID_SOURCE,
  detailURL,
  initials,
  kindLabel,
  messageOf,
  nameIdFormatOptions,
  parseList,
  ReadonlyMeta,
  SAML_DEFAULT_NAMEID_FORMAT,
  SectionTitle,
  signInRuleWeakerThanDefault,
  signInStrengthOptions,
  SourceAttributeSelect,
  statusOptions,
  summarizeSignInRule,
  TOKEN_TYPE_SAML11,
  wsfedTokenTypeOptions,
} from './AdminApplicationsShared'

const refusedFieldID = (field: string) => `refused-${field.replace('.', '-')}`

// refusalOf は、保存の拒否がどの欄によるものかを応答から読む。示されていなければ null を返す。
function refusalOf(cause: unknown): { fields: string[]; detail: string } | null {
  if (!(cause instanceof AuthenticationAPIError)) return null
  const fields = (cause.body as { fields?: string[] } | undefined)?.fields
  return fields?.length ? { fields, detail: cause.message } : null
}

export function AdminApplicationEditPage({
  csrfToken,
  actorUsername,
  detail,
  samlIDPProfiles: initialSamlIDPProfiles = [],
  entitlementConnections = [],
  userAttributes = [],
  directoryConnectors = [],
}: {
  csrfToken: string
  actorUsername?: string
  detail: AdminApplicationDetailResponse
  samlIDPProfiles?: SamlIdentityProviderProfileAdminResponse[]
  entitlementConnections?: McpResourceServerResponse[]
  userAttributes?: UserAttributeDef[]
  directoryConnectors?: DirectoryConnector[]
}) {
  const app = detail.application
  const entra = useDictionary(microsoft365FederationDictionary)
  // Entra ID のクレーム発行の設定は Entra の連携が持つ（REQ-APPLICATION-019）。
  const editableWsFed = detail.wsfed?.wtrealm === ENTRA_REALM ? undefined : detail.wsfed
  const [name, setName] = useState(app.name)
  const [iconFile, setIconFile] = useState<File | null>(null)
  const [iconPreviewURL, setIconPreviewURL] = useState('')
  const [removeIcon, setRemoveIcon] = useState(false)
  const iconSelectionToken = useRef(0)
  const iconInputRef = useRef<HTMLInputElement>(null)
  const [launchURL, setLaunchURL] = useState(app.launch_url ?? '')
  const [status, setStatus] = useState<ApplicationStatus>(app.status)
  const [redirects, setRedirects] = useState((detail.oidc?.redirect_uris ?? []).join('\n'))
  const [scope, setScope] = useState(detail.oidc?.scope ?? '')
  const [grantTypes, setGrantTypes] = useState((detail.oidc?.grant_types ?? []).join(', '))
  const [responseTypes, setResponseTypes] = useState((detail.oidc?.response_types ?? []).join(', '))
  const [requirePAR, setRequirePAR] = useState(
    detail.oidc?.require_pushed_authorization_requests ?? false,
  )
  const [dpopBound, setDpopBound] = useState(detail.oidc?.dpop_bound_access_tokens ?? false)
  const [oidcSubSource, setOidcSubSource] = useState(
    detail.oidc?.sub_source_attribute || DEFAULT_NAMEID_SOURCE,
  )
  const [oidcRules, setOidcRules] = useState<ClaimMappingRule[]>(detail.oidc?.rules ?? [])
  const [entitlementResourceIDs, setEntitlementResourceIDs] = useState(
    detail.oidc?.mcp_entitlement_resource_ids ?? [],
  )
  const [replies, setReplies] = useState((detail.wsfed?.reply_urls ?? []).join('\n'))
  const [audience, setAudience] = useState(detail.wsfed?.audience ?? '')
  const [tokenType, setTokenType] = useState<WsFedTokenType>(
    detail.wsfed?.token_type || TOKEN_TYPE_SAML11,
  )
  const [nameIDFormat, setNameIDFormat] = useState(
    detail.wsfed?.name_id_format || DEFAULT_NAMEID_FORMAT,
  )
  const [nameIDSource, setNameIDSource] = useState(
    detail.wsfed?.name_id_source || DEFAULT_NAMEID_SOURCE,
  )
  const [wsfedRules, setWsfedRules] = useState<ClaimMappingRule[]>(detail.wsfed?.rules ?? [])
  const [usernameTokenAttribute, setUsernameTokenAttribute] = useState(
    detail.wsfed?.username_token_identifier?.attribute_key ?? '',
  )
  const [usernameTokenConnector, setUsernameTokenConnector] = useState(
    detail.wsfed?.username_token_identifier?.connector_id ?? '',
  )
  const [samlACS, setSamlACS] = useState((detail.saml?.acs_urls ?? []).join('\n'))
  const samlIDPProfileID = useRef(detail.saml?.idp_profile_id ?? 'default')
  const [samlSLO, setSamlSLO] = useState(detail.saml?.slo_url ?? '')
  const [samlAudience, setSamlAudience] = useState(detail.saml?.audience ?? '')
  const [samlNameIDFormat, setSamlNameIDFormat] = useState(
    detail.saml?.name_id_format || SAML_DEFAULT_NAMEID_FORMAT,
  )
  const [samlNameIDSource, setSamlNameIDSource] = useState(
    detail.saml?.name_id_source || DEFAULT_NAMEID_SOURCE,
  )
  const [samlSignAssertion, setSamlSignAssertion] = useState(detail.saml?.sign_assertion ?? true)
  const [samlSignResponse, setSamlSignResponse] = useState(detail.saml?.sign_response ?? false)
  const [samlWantSignedRequests, setSamlWantSignedRequests] = useState(
    detail.saml?.want_authn_requests_signed ?? false,
  )
  const [samlSigningCert, setSamlSigningCert] = useState(
    detail.saml?.authn_request_signing_certificate_pem ?? '',
  )
  const [samlRules, setSamlRules] = useState<ClaimMappingRule[]>(detail.saml?.rules ?? [])
  const { base: initialSignInRule, rest: otherSignInRules } = splitSignInRules(
    detail.sign_in_policy?.policy?.rules,
  )
  const [signInEnabled, setSignInEnabled] = useState(
    Boolean(initialSignInRule?.enabled || otherSignInRules.some((rule) => rule.enabled)),
  )
  const [signInRisk, setSignInRisk] = useState(() => riskSettingsOf(otherSignInRules))
  const [signInStrength, setSignInStrength] = useState<RequiredAuthnStrength>(
    initialSignInRule?.required_authn.strength ?? 'password',
  )
  const [signInReauthMaxAge, setSignInReauthMaxAge] = useState(
    initialSignInRule?.condition.reauth_max_age_seconds?.toString() ?? '',
  )
  const [signInNetworkCIDRs, setSignInNetworkCIDRs] = useState(
    (initialSignInRule?.condition.network_allow_cidrs ?? []).join('\n'),
  )
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  // 途中の保存が失敗した後の再送は、すでに保存した値とそのタグを基準にする。
  const [saved, setSaved] = useState(detail)
  const [refusal, setRefusal] = useState<{ fields: string[]; detail: string } | null>(null)
  const signInView = saved.sign_in_policy
  const t = useDictionary(adminApplicationsDictionary)
  const cimd = Boolean(detail.oidc?.client_id_metadata_document)
  const riskText = useDictionary(signInRiskRuleDictionary)
  // 種類ごとの欄を送信の前にすべて検査する。どれかが不正なまま途中の API まで進むと、
  // 先に送った基本情報だけが保存された状態で失敗するためである。
  const schema = useMemo(
    () =>
      formSchema({
        name: requiredText(),
        launch_url: app.kind === 'weblink' ? requiredUrl() : optionalUrl(),
        redirects: when(
          Boolean(detail.oidc) && !cimd && app.kind !== 'service',
          urlList(parseList, { required: true }),
        ),
        scope: when(Boolean(detail.oidc), scopeText()),
        replies: when(Boolean(editableWsFed), urlList(parseList, { required: true })),
        acs: when(Boolean(detail.saml), urlList(parseList, { required: true })),
        slo: when(Boolean(detail.saml), optionalUrl({}, LENGTH.uri)),
        signingCert: when(Boolean(detail.saml), pemText(samlWantSignedRequests)),
        reauth: when(signInEnabled, optionalPositiveInteger()),
        cidrs: when(signInEnabled, cidrList()),
      }),
    [
      app.kind,
      detail.oidc,
      cimd,
      editableWsFed,
      detail.saml,
      samlWantSignedRequests,
      signInEnabled,
    ],
  )
  const form = useFormValidation(schema, {
    name,
    launch_url: launchURL,
    redirects,
    scope,
    replies,
    acs: samlACS,
    slo: samlSLO,
    signingCert: samlSigningCert,
    reauth: signInReauthMaxAge,
    cidrs: signInNetworkCIDRs,
  })
  async function selectIconFile(file: File | null) {
    const token = ++iconSelectionToken.current
    if (!file) {
      setError('')
      setIconFile(null)
      setRemoveIcon(false)
      return
    }
    const validationError = await validateApplicationIconFile(file)
    if (token !== iconSelectionToken.current) return
    if (validationError) {
      setIconFile(null)
      setRemoveIcon(false)
      setError(validationError === 'too-large' ? t.iconTooLargeError : t.iconInvalidTypeError)
      return
    }
    setError('')
    setIconFile(file)
    setRemoveIcon(false)
  }
  useEffect(() => {
    if (!iconFile) {
      setIconPreviewURL('')
      return
    }
    const url = URL.createObjectURL(iconFile)
    setIconPreviewURL(url)
    return () => URL.revokeObjectURL(url)
  }, [iconFile])

  const iconPreview = iconPreviewURL || (removeIcon ? '' : safeApplicationIconURL(app.icon_url))

  function cimdPatch(nextScope: string): ApplicationOidcConfigUpdateRequest {
    return nextScope !== saved.oidc?.scope ? { scope: nextScope } : {}
  }

  function oidcConfigPatch(data: {
    redirects?: string[]
    scope?: string
  }): ApplicationOidcConfigUpdateRequest {
    const current = saved.oidc
    const patch: ApplicationOidcConfigUpdateRequest = {}
    if (!current) return patch
    const nextRedirects = data.redirects ?? []
    if (app.kind !== 'service' && nextRedirects.join(',') !== current.redirect_uris.join(',')) {
      patch.redirect_uris = nextRedirects
    }
    if ((data.scope ?? '') !== current.scope) patch.scope = data.scope ?? ''
    // 自由入力なので、契約の値かどうかは API が確かめる。
    const nextGrants = parseList(grantTypes) as GrantType[]
    if (nextGrants.join(',') !== current.grant_types.join(',')) patch.grant_types = nextGrants
    const nextResponses = parseList(responseTypes) as ResponseType[]
    if (nextResponses.join(',') !== current.response_types.join(',')) {
      patch.response_types = nextResponses
    }
    if (requirePAR !== current.require_pushed_authorization_requests) {
      patch.require_pushed_authorization_requests = requirePAR
    }
    if (dpopBound !== current.dpop_bound_access_tokens) patch.dpop_bound_access_tokens = dpopBound
    if (oidcSubSource.trim() !== (current.sub_source_attribute || '')) {
      patch.sub_source_attribute = oidcSubSource.trim()
    }
    if (JSON.stringify(oidcRules) !== JSON.stringify(current.rules ?? [])) patch.rules = oidcRules
    if (
      JSON.stringify(entitlementResourceIDs) !==
      JSON.stringify(current.mcp_entitlement_resource_ids ?? [])
    ) {
      patch.mcp_entitlement_resource_ids = entitlementResourceIDs
    }
    return patch
  }

  // アイコンはほかの設定と別に確定する。最後に保存し、失敗したときは保存済みの変更と区別して伝える。
  async function saveIcon(): Promise<boolean> {
    try {
      if (removeIcon && app.icon_object_key) await deleteApplicationIcon(csrfToken, app.id)
      if (iconFile) {
        if (iconFile.size > MAX_APPLICATION_ICON_BYTES)
          throw new AuthenticationAPIError(t.iconTooLargeError)
        await uploadApplicationIcon(csrfToken, app.id, iconFile)
      }
      return true
    } catch (cause) {
      const reason = messageOf(cause, t.applicationUpdateFailedError)
      setError(t.iconChangeFailedError.replace('{reason}', reason))
      setSaving(false)
      return false
    }
  }

  const refused = (field: string) => refusal?.fields.includes(field) ?? false
  const refusedProps = (field: string) =>
    refused(field) ? { 'aria-invalid': true, 'aria-describedby': refusedFieldID(field) } : {}
  const refusedMessage = (field: string) =>
    refused(field) ? (
      <p id={refusedFieldID(field)} className="text-xs leading-5 text-destructive">
        {t.refusedFieldError.replace('{detail}', refusal?.detail ?? '')}
      </p>
    ) : null

  async function submit(event: FormEvent) {
    event.preventDefault()
    const data = form.data
    if (!data) {
      form.revealAll()
      return
    }
    const identifierChanged =
      detail.wsfed &&
      (usernameTokenAttribute !== (detail.wsfed.username_token_identifier?.attribute_key ?? '') ||
        (usernameTokenAttribute &&
          usernameTokenConnector !== (detail.wsfed.username_token_identifier?.connector_id ?? '')))
    if (identifierChanged && usernameTokenAttribute && !usernameTokenConnector) {
      setError(t.usernameTokenConnectorRequired)
      return
    }
    setSaving(true)
    setError('')
    setRefusal(null)
    try {
      const metaPatch: AdminApplicationUpdateRequest = {}
      if (data.name !== saved.application.name) metaPatch.name = data.name
      const nextLaunchURL = data.launch_url ?? ''
      if (app.kind !== 'service' && nextLaunchURL !== (saved.application.launch_url ?? '')) {
        metaPatch.launch_url = nextLaunchURL
      }
      if (status !== saved.application.status) metaPatch.status = status
      const metaChanged = Object.keys(metaPatch).length > 0
      if (saved.oidc) {
        const oidcPatch = cimd ? cimdPatch(data.scope ?? '') : oidcConfigPatch(data)
        const oidcChanged = Object.keys(oidcPatch).length > 0
        if (metaChanged || oidcChanged) {
          const updated = await updateOidcApplicationSettings(
            csrfToken,
            app.id,
            {
              application: metaChanged ? metaPatch : undefined,
              oidc: oidcChanged ? oidcPatch : undefined,
            },
            saved.application,
          )
          setSaved((current) => ({
            ...current,
            application: updated.application,
            oidc: updated.oidc,
          }))
        }
      } else if (metaChanged) {
        const updated = await updateAdminApplication(
          csrfToken,
          app.id,
          metaPatch,
          saved.application,
        )
        setSaved((current) => ({ ...current, application: updated }))
      }
      if (editableWsFed) {
        const nextReplies = data.replies ?? []
        const changed =
          nextReplies.join(',') !== editableWsFed.reply_urls.join(',') ||
          audience.trim() !== editableWsFed.audience ||
          tokenType !== editableWsFed.token_type ||
          nameIDFormat !== editableWsFed.name_id_format ||
          nameIDSource.trim() !== editableWsFed.name_id_source ||
          JSON.stringify(wsfedRules) !== JSON.stringify(editableWsFed.rules ?? [])
        if (changed) {
          await updateApplicationWsFedConfig(csrfToken, app.id, {
            reply_urls: nextReplies,
            audience: audience.trim(),
            token_type: tokenType,
            name_id_format: nameIDFormat,
            name_id_source: nameIDSource.trim(),
            rules: wsfedRules,
          })
        }
      }
      if (identifierChanged) {
        await updateApplicationWsFedConfig(csrfToken, app.id, {
          username_token_identifier: usernameTokenAttribute
            ? { attribute_key: usernameTokenAttribute, connector_id: usernameTokenConnector }
            : null,
        })
      }
      if (detail.saml) {
        const nextACS = data.acs ?? []
        const nextSLO = data.slo ?? ''
        const nextSigningCert = data.signingCert ?? ''
        const changed =
          nextACS.join(',') !== detail.saml.acs_urls.join(',') ||
          samlIDPProfileID.current !== detail.saml.idp_profile_id ||
          nextSLO !== detail.saml.slo_url ||
          samlAudience.trim() !== detail.saml.audience ||
          samlNameIDFormat !== detail.saml.name_id_format ||
          samlNameIDSource.trim() !== detail.saml.name_id_source ||
          samlSignAssertion !== detail.saml.sign_assertion ||
          samlSignResponse !== detail.saml.sign_response ||
          samlWantSignedRequests !== (detail.saml.want_authn_requests_signed ?? false) ||
          nextSigningCert !== (detail.saml.authn_request_signing_certificate_pem ?? '') ||
          JSON.stringify(samlRules) !== JSON.stringify(detail.saml.rules ?? [])
        if (changed) {
          await updateApplicationSamlConfig(csrfToken, app.id, {
            idp_profile_id: samlIDPProfileID.current,
            acs_urls: nextACS,
            slo_url: nextSLO,
            audience: samlAudience.trim(),
            name_id_format: samlNameIDFormat,
            name_id_source: samlNameIDSource.trim(),
            sign_assertion: samlSignAssertion,
            sign_response: samlSignResponse,
            want_authn_requests_signed: samlWantSignedRequests,
            authn_request_signing_certificate_pem: nextSigningCert,
            rules: samlRules,
          })
        }
      }
      const reauthMaxAge = data.reauth
      const networkCIDRs = data.cidrs ?? []
      const nextSignInRules: SignInRule[] = signInEnabled
        ? [
            {
              rule_id: initialSignInRule?.rule_id ?? '',
              name: 'app-override',
              enabled: true,
              required_authn: {
                strength: signInStrength,
              },
              condition: {
                reauth_max_age_seconds: reauthMaxAge,
                network_allow_cidrs: networkCIDRs.length > 0 ? networkCIDRs : undefined,
              },
            },
            ...riskRulesFrom(signInRisk, otherSignInRules),
          ]
        : []
      const prevSignInRules = signInView?.policy?.rules ?? []
      if (JSON.stringify(nextSignInRules) !== JSON.stringify(prevSignInRules)) {
        const updated = await updateAppSignInPolicy(
          csrfToken,
          app.id,
          nextSignInRules,
          signInView ?? undefined,
        )
        setSaved((current) => ({ ...current, sign_in_policy: updated }))
      }
      if (!(await saveIcon())) return
      window.location.assign(detailURL(app.id))
    } catch (cause) {
      setRefusal(refusalOf(cause))
      setError(messageOf(cause, t.applicationUpdateFailedError))
      setSaving(false)
    }
  }

  return (
    <AdminShell
      active="applications"
      actorUsername={actorUsername}
      title={t.editTitle.replace('{name}', app.name)}
      description={kindLabel(app, t)}
      actions={
        <div className="flex items-center gap-2">
          <a
            href={detailURL(app.id)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm font-semibold text-slate-700 transition-colors hover:bg-slate-50"
          >
            <IconArrowLeft size={16} aria-hidden="true" />
            {t.backToDetail}
          </a>
          <ProvisioningNavButton app={app} />
        </div>
      }
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <div className="grid admin-form gap-6">
        <Card className="p-6">
          <form onSubmit={submit} className="grid gap-6">
            <section className="grid gap-4">
              <SectionTitle>{t.basicInfoHeading}</SectionTitle>
              <div className="grid gap-1.5">
                <Label htmlFor="edit-name" required>
                  {t.nameFieldLabel}
                </Label>
                <Input
                  id="edit-name"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  required
                  {...form.fieldProps('name')}
                  {...refusedProps('application.name')}
                />
                <FieldError form={form} name="name" />
                {refusedMessage('application.name')}
              </div>
              <div className="grid gap-2">
                <Label htmlFor="edit-icon-file">{t.iconImageFieldLabel}</Label>
                <fieldset
                  className="flex items-center gap-3 rounded-lg border border-dashed border-slate-300 p-3"
                  onDragOver={(event) => event.preventDefault()}
                  onDrop={(event) => {
                    event.preventDefault()
                    void selectIconFile(event.dataTransfer.files?.[0] ?? null)
                  }}
                >
                  {iconPreview ? (
                    <img
                      src={iconPreview}
                      alt=""
                      className="size-14 rounded-lg border border-slate-200 object-cover"
                    />
                  ) : (
                    <span className="flex size-14 items-center justify-center rounded-lg border border-blue-100 bg-blue-50 text-sm font-bold text-blue-700">
                      {initials(name)}
                    </span>
                  )}
                  <div className="grid flex-1 gap-2 sm:flex sm:items-center">
                    <input
                      ref={iconInputRef}
                      id="edit-icon-file"
                      type="file"
                      accept="image/png,image/jpeg,image/webp,image/gif"
                      className="hidden"
                      onChange={(e) => {
                        void selectIconFile(e.target.files?.[0] ?? null)
                      }}
                    />
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => iconInputRef.current?.click()}
                    >
                      <IconUpload size={16} aria-hidden="true" />
                      {t.chooseIconFile}
                    </Button>
                    <span className="text-sm text-slate-500">
                      {iconFile?.name ?? t.noIconFileChosen}
                    </span>
                    {app.icon_object_key || iconFile ? (
                      <Button
                        type="button"
                        variant="outline"
                        onClick={() => {
                          setIconFile(null)
                          setRemoveIcon(true)
                        }}
                      >
                        <IconTrash size={16} aria-hidden="true" />
                        {t.delete}
                      </Button>
                    ) : null}
                  </div>
                </fieldset>
                <p className="text-xs text-slate-500">{t.iconHelpText}</p>
              </div>
              {app.kind !== 'service' ? (
                <div className="grid gap-1.5">
                  <Label htmlFor="edit-launch">{t.launchUrlFieldLabel}</Label>
                  <Input
                    id="edit-launch"
                    value={launchURL}
                    onChange={(e) => setLaunchURL(e.target.value)}
                    placeholder="https://app.example.com/launch"
                    {...form.fieldProps('launch_url')}
                  />
                  <FieldError form={form} name="launch_url" />
                </div>
              ) : null}
              <div className="grid gap-1.5">
                <Label>{t.statusFieldLabel}</Label>
                <Select
                  value={status}
                  onValueChange={(v) => setStatus(v as ApplicationStatus)}
                  options={statusOptions(t)}
                  className="w-40"
                />
              </div>
            </section>
            {detail.oidc ? (
              <section className="grid gap-4 border-t border-slate-200 pt-5">
                <div className="flex items-center gap-2">
                  <IconKey size={16} className="text-slate-400" aria-hidden="true" />
                  <SectionTitle>
                    {app.kind === 'service' ? t.serviceKindSectionHeading : t.oidcSectionHeading}
                  </SectionTitle>
                </div>
                <CopyableField
                  label={cimd ? t.clientIdMetadataDocumentFieldLabel : t.clientIdFieldLabel}
                  value={detail.oidc.client_id}
                />
                {!cimd && app.kind !== 'service' ? (
                  <div className="grid gap-1.5">
                    <Label htmlFor="edit-redirects" required>
                      {t.redirectUriFieldLabel}
                    </Label>
                    <textarea
                      id="edit-redirects"
                      value={redirects}
                      onChange={(e) => setRedirects(e.target.value)}
                      rows={3}
                      className="rounded-lg border border-slate-300 bg-white px-3 py-2 font-mono text-xs focus:border-blue-600 focus:outline-none focus:ring-3 focus:ring-blue-600/10"
                      placeholder="https://app.example.com/callback"
                      {...form.fieldProps('redirects')}
                      {...refusedProps('oidc.redirect_uris')}
                    />
                    <FieldError form={form} name="redirects" />
                    {refusedMessage('oidc.redirect_uris')}
                    <p className="text-xs text-slate-500">{t.redirectUriHelp}</p>
                  </div>
                ) : null}
                <div className="grid gap-1.5">
                  <Label htmlFor="edit-scope">
                    {cimd ? t.cimdScopeFieldLabel : t.scopeFieldLabel}
                  </Label>
                  <Input
                    id="edit-scope"
                    value={scope}
                    onChange={(e) => setScope(e.target.value)}
                    className="font-mono text-xs"
                    placeholder="openid profile email"
                    {...form.fieldProps('scope')}
                    {...refusedProps('oidc.scope')}
                  />
                  <FieldError form={form} name="scope" />
                  {refusedMessage('oidc.scope')}
                </div>
                {!cimd ? (
                  <>
                    {app.kind !== 'service' ? (
                      <div className="grid items-start gap-4 sm:grid-cols-2">
                        <div className="grid gap-1.5">
                          <Label htmlFor="edit-grant-types">{t.grantTypesFieldLabel}</Label>
                          <Input
                            id="edit-grant-types"
                            value={grantTypes}
                            onChange={(e) => setGrantTypes(e.target.value)}
                            className="font-mono text-xs"
                            placeholder="authorization_code, refresh_token"
                            {...refusedProps('oidc.grant_types')}
                          />
                          {refusedMessage('oidc.grant_types')}
                          <p className="text-xs text-slate-500">{t.grantTypesHelp}</p>
                        </div>
                        <div className="grid gap-1.5">
                          <Label htmlFor="edit-response-types">{t.responseTypesFieldLabel}</Label>
                          <Input
                            id="edit-response-types"
                            value={responseTypes}
                            onChange={(e) => setResponseTypes(e.target.value)}
                            className="font-mono text-xs"
                            placeholder="code"
                            {...refusedProps('oidc.response_types')}
                          />
                          {refusedMessage('oidc.response_types')}
                          <p className="text-xs text-slate-500">{t.responseTypesHelp}</p>
                        </div>
                      </div>
                    ) : null}
                    <div className="grid gap-2.5">
                      <label className="flex items-center gap-3 text-sm font-medium text-slate-700">
                        <input
                          type="checkbox"
                          checked={requirePAR}
                          onChange={(e) => setRequirePAR(e.target.checked)}
                          className="size-4"
                        />
                        {t.requirePARLabel}
                      </label>
                      <label className="flex items-center gap-3 text-sm font-medium text-slate-700">
                        <input
                          type="checkbox"
                          checked={dpopBound}
                          onChange={(e) => setDpopBound(e.target.checked)}
                          className="size-4"
                        />
                        {t.requireDpopLabel}
                      </label>
                    </div>
                    <div className="grid gap-3 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs sm:grid-cols-3">
                      <ReadonlyMeta label={t.clientTypeMetaLabel} value={detail.oidc.client_type} />
                      <ReadonlyMeta
                        label={t.authMethodMetaLabel}
                        value={detail.oidc.token_endpoint_auth_method}
                      />
                      <ReadonlyMeta
                        label={t.fapiProfileMetaLabel}
                        value={detail.oidc.fapi_profile}
                      />
                    </div>
                    <div className="grid gap-1.5">
                      <Label htmlFor="edit-oidc-sub-source">{t.subSourceAttributeFieldLabel}</Label>
                      <SourceAttributeSelect
                        id="edit-oidc-sub-source"
                        value={oidcSubSource}
                        onChange={setOidcSubSource}
                      />
                      <p className="text-xs text-slate-500">{t.subSourceAttributeHelp}</p>
                    </div>
                    <div className="grid gap-1.5">
                      <Label>{t.claimMappingRulesFieldLabel}</Label>
                      <ClaimRulesEditor rules={oidcRules} onChange={setOidcRules} t={t} />
                      <p className="text-xs text-slate-500">{t.claimMappingRulesHelp}</p>
                    </div>
                    <ClaimReleaseAttributesPreview />
                    {app.kind !== 'service' ? (
                      <fieldset className="grid gap-2">
                        <legend className="text-sm font-medium">{t.mcpEntitlementsHeading}</legend>
                        <p className="text-xs text-slate-500">{t.mcpEntitlementsHelp}</p>
                        {entitlementConnections.map((connection) => (
                          <label key={connection.id} className="flex items-start gap-2 text-sm">
                            <input
                              type="checkbox"
                              checked={entitlementResourceIDs.includes(connection.id)}
                              onChange={(event) => {
                                setEntitlementResourceIDs((ids) =>
                                  event.target.checked
                                    ? [...ids, connection.id]
                                    : ids.filter((id) => id !== connection.id),
                                )
                              }}
                            />
                            <span>
                              {connection.name}
                              <span className="block break-all text-xs text-slate-500">
                                {connection.resource}
                              </span>
                            </span>
                          </label>
                        ))}
                        {entitlementResourceIDs
                          .filter(
                            (id) =>
                              !entitlementConnections.some((connection) => connection.id === id),
                          )
                          .map((id) => (
                            <label key={id} className="flex items-start gap-2 text-sm">
                              <input
                                type="checkbox"
                                checked
                                onChange={() =>
                                  setEntitlementResourceIDs((ids) =>
                                    ids.filter((value) => value !== id),
                                  )
                                }
                              />
                              <span>
                                {t.mcpEntitlementsDeletedConnection} ({id})
                              </span>
                            </label>
                          ))}
                        {entitlementConnections.length === 0 &&
                        entitlementResourceIDs.length === 0 ? (
                          <p className="text-sm text-slate-500">{t.mcpEntitlementsNoConnections}</p>
                        ) : null}
                      </fieldset>
                    ) : null}
                  </>
                ) : null}
              </section>
            ) : null}
            {editableWsFed ? (
              <section className="grid gap-4 border-t border-slate-200 pt-5">
                <div className="flex items-center gap-2">
                  <IconWorldShare size={16} className="text-slate-400" aria-hidden="true" />
                  <SectionTitle>{t.wsFedSectionHeading}</SectionTitle>
                </div>
                <CopyableField label={t.wtrealmFieldLabel} value={editableWsFed.wtrealm} />
                <div className="grid gap-1.5">
                  <Label htmlFor="edit-replies" required>
                    {t.replyUrlFieldLabel}
                  </Label>
                  <textarea
                    id="edit-replies"
                    value={replies}
                    onChange={(e) => setReplies(e.target.value)}
                    rows={2}
                    className="rounded-lg border border-slate-300 bg-white px-3 py-2 font-mono text-xs focus:border-blue-600 focus:outline-none focus:ring-3 focus:ring-blue-600/10"
                    placeholder="https://app.example.com/wsfed"
                    {...form.fieldProps('replies')}
                  />
                  <FieldError form={form} name="replies" />
                </div>
                <div className="grid gap-1.5">
                  <Label>{t.nameIdFormatFieldLabel}</Label>
                  <Select
                    value={nameIDFormat}
                    onValueChange={setNameIDFormat}
                    options={nameIdFormatOptions(t)}
                    className="w-full"
                  />
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="edit-nameid-source">{t.nameIdSourceFieldLabel}</Label>
                  <SourceAttributeSelect
                    id="edit-nameid-source"
                    value={nameIDSource}
                    onChange={setNameIDSource}
                  />
                </div>
                <div className="grid items-start gap-4 sm:grid-cols-2">
                  <div className="grid gap-1.5">
                    <Label htmlFor="edit-audience" optional>
                      {t.audienceOptionalFieldLabel}
                    </Label>
                    <Input
                      id="edit-audience"
                      value={audience}
                      onChange={(e) => setAudience(e.target.value)}
                      className="font-mono text-xs"
                      placeholder={t.audiencePlaceholderDefault}
                    />
                  </div>
                  <div className="grid gap-1.5">
                    <Label>{t.tokenTypeSamlVersionFieldLabel}</Label>
                    <Select
                      value={tokenType}
                      onValueChange={(v) => setTokenType(v as WsFedTokenType)}
                      options={wsfedTokenTypeOptions(t)}
                      className="w-full"
                    />
                  </div>
                </div>
                <div className="grid gap-1.5">
                  <Label>{t.claimMappingRulesFieldLabel}</Label>
                  <ClaimRulesEditor rules={wsfedRules} onChange={setWsfedRules} t={t} />
                  <p className="text-xs text-slate-500">{t.claimMappingRulesHelp}</p>
                </div>
                <ClaimReleaseAttributesPreview />
              </section>
            ) : null}
            {detail.wsfed ? (
              <section className="grid gap-4 border-t border-slate-200 pt-5">
                <SectionTitle>{t.usernameTokenSection}</SectionTitle>
                <div className="grid gap-1.5">
                  <Label htmlFor="ws-trust-identifier-attribute">{t.usernameTokenAttribute}</Label>
                  <Select
                    id="ws-trust-identifier-attribute"
                    value={usernameTokenAttribute}
                    onValueChange={setUsernameTokenAttribute}
                    options={[
                      { value: '', label: t.usernameTokenDefault },
                      ...userAttributes
                        .filter(
                          (def) =>
                            def.type === 'string' &&
                            def.unique &&
                            def.case_insensitive &&
                            !def.editable_by_user &&
                            !def.multi_valued,
                        )
                        .map((def) => ({ value: def.key, label: def.label || def.key })),
                    ]}
                  />
                </div>
                {usernameTokenAttribute ? (
                  <div className="grid gap-1.5">
                    <Label htmlFor="ws-trust-identifier-connector">
                      {t.usernameTokenConnector}
                    </Label>
                    <Select
                      id="ws-trust-identifier-connector"
                      value={usernameTokenConnector}
                      onValueChange={setUsernameTokenConnector}
                      options={directoryConnectors
                        .filter(
                          (connector) =>
                            connector.status === 'active' &&
                            connector.delegated_authentication_enabled,
                        )
                        .map((connector) => ({
                          value: connector.id,
                          label: connector.display_name,
                        }))}
                    />
                  </div>
                ) : null}
              </section>
            ) : null}
            {detail.saml ? (
              <AdminApplicationSamlFormSection
                fields={{
                  acs: {
                    props: form.fieldProps('acs'),
                    error: <FieldError form={form} name="acs" />,
                  },
                  slo: {
                    props: form.fieldProps('slo'),
                    error: <FieldError form={form} name="slo" />,
                  },
                  signingCert: {
                    props: form.fieldProps('signingCert'),
                    error: <FieldError form={form} name="signingCert" />,
                  },
                }}
                csrfToken={csrfToken}
                applicationName={app.name}
                entityID={detail.saml.entity_id}
                initialProfiles={initialSamlIDPProfiles}
                initialProfileID={samlIDPProfileID.current}
                disabled={saving}
                acs={samlACS}
                slo={samlSLO}
                audience={samlAudience}
                nameIDFormat={samlNameIDFormat}
                nameIDSource={samlNameIDSource}
                signAssertion={samlSignAssertion}
                signResponse={samlSignResponse}
                wantSignedRequests={samlWantSignedRequests}
                signingCertificate={samlSigningCert}
                rules={samlRules}
                onProfileChange={(value) => {
                  samlIDPProfileID.current = value
                }}
                onACSChange={setSamlACS}
                onSLOChange={setSamlSLO}
                onAudienceChange={setSamlAudience}
                onNameIDFormatChange={setSamlNameIDFormat}
                onNameIDSourceChange={setSamlNameIDSource}
                onSignAssertionChange={setSamlSignAssertion}
                onSignResponseChange={setSamlSignResponse}
                onWantSignedRequestsChange={setSamlWantSignedRequests}
                onSigningCertificateChange={setSamlSigningCert}
                onRulesChange={setSamlRules}
                onError={setError}
                t={t}
              />
            ) : null}

            {app.kind !== 'service' ? (
              <section className="grid gap-4 border-t border-slate-200 pt-5">
                <div className="flex items-center gap-2">
                  <IconKey size={16} className="text-slate-400" aria-hidden="true" />
                  <SectionTitle>{t.signInPolicySectionHeading}</SectionTitle>
                </div>
                {detail.wsfed && !editableWsFed ? (
                  <p className="text-sm text-slate-600">{entra.activeSignInPolicyHint}</p>
                ) : null}
                <label className="flex items-center gap-3 text-sm font-medium text-slate-700">
                  <input
                    type="checkbox"
                    checked={signInEnabled}
                    onChange={(e) => setSignInEnabled(e.target.checked)}
                    className="size-4"
                  />
                  {t.overrideTenantDefaultLabel}
                </label>
                {signInEnabled ? (
                  <div className="grid gap-4 rounded-lg border border-slate-200 bg-slate-50 p-4">
                    <div className="grid gap-1.5">
                      <Label>{t.requiredAuthnStrengthFieldLabel}</Label>
                      <Select
                        value={signInStrength}
                        onValueChange={(value) => setSignInStrength(value as RequiredAuthnStrength)}
                        options={signInStrengthOptions(t)}
                        className="w-full"
                      />
                      <p className="text-xs text-slate-500">{t.mfaStepUpHelp}</p>
                    </div>
                    <div className="grid gap-1.5">
                      <Label htmlFor="edit-sign-in-reauth">{t.reauthSecondsFieldLabel}</Label>
                      <Input
                        id="edit-sign-in-reauth"
                        type="number"
                        min="1"
                        value={signInReauthMaxAge}
                        onChange={(e) => setSignInReauthMaxAge(e.target.value)}
                        placeholder={t.reauthSecondsPlaceholder}
                        {...form.fieldProps('reauth')}
                      />
                      <FieldError form={form} name="reauth" />
                      <p className="text-xs text-slate-500">{t.reauthSecondsHelp}</p>
                    </div>
                    <div className="grid gap-1.5">
                      <Label htmlFor="edit-sign-in-cidrs">{t.allowedNetworksFieldLabel}</Label>
                      <textarea
                        id="edit-sign-in-cidrs"
                        value={signInNetworkCIDRs}
                        onChange={(e) => setSignInNetworkCIDRs(e.target.value)}
                        rows={3}
                        spellCheck={false}
                        className="rounded-lg border border-slate-300 bg-white px-3 py-2 font-mono text-xs focus:border-blue-600 focus:outline-none focus:ring-3 focus:ring-blue-600/10"
                        placeholder={'10.0.0.0/8\n192.168.1.0/24'}
                        {...form.fieldProps('cidrs')}
                      />
                      <FieldError form={form} name="cidrs" />
                      <p className="text-xs text-slate-500">{t.allowedNetworksHelp}</p>
                    </div>
                    <SignInRiskRuleFields
                      idPrefix="edit-sign-in"
                      value={signInRisk}
                      preserved={preservedRules(otherSignInRules).length}
                      onChange={setSignInRisk}
                    />
                  </div>
                ) : null}
                {(() => {
                  const defaultRules = signInView?.tenant_default?.rules ?? []
                  const appRule = appRuleFromInputs(
                    signInStrength,
                    signInReauthMaxAge,
                    signInNetworkCIDRs,
                  )
                  const appRiskRules = riskRulesFrom(signInRisk, otherSignInRules).filter(
                    (r) => r.enabled,
                  )
                  const effectiveSummary = signInEnabled
                    ? [appRule, ...appRiskRules]
                        .map((rule) => summarizeSignInRule(rule, t, riskText))
                        .join('、')
                    : defaultRules
                        .filter((r) => r.enabled)
                        .map((rule) => summarizeSignInRule(rule, t, riskText))
                        .join('、') || t.noAdditionalRequirementsNotice
                  const weaker =
                    signInEnabled &&
                    (signInRuleWeakerThanDefault(appRule, defaultRules) ||
                      riskRulesWeakerThanDefault(appRiskRules, defaultRules))
                  return (
                    <div className="grid gap-3 rounded-lg border border-slate-200 bg-white p-4">
                      <div className="grid gap-1">
                        <p className="text-xs font-semibold text-slate-500">
                          {t.tenantDefaultLabel}
                        </p>
                        {defaultRules.filter((r) => r.enabled).length > 0 ? (
                          <ul className="grid gap-1 text-xs text-slate-600">
                            {defaultRules
                              .filter((r) => r.enabled)
                              .map((rule) => (
                                <li key={rule.rule_id}>{summarizeSignInRule(rule, t, riskText)}</li>
                              ))}
                          </ul>
                        ) : (
                          <p className="text-xs text-slate-500">
                            {t.noAdditionalRequirementsNotice}
                          </p>
                        )}
                      </div>
                      <div className="grid gap-1">
                        <p className="text-xs font-semibold text-slate-500">
                          {t.effectivePolicyLabel}
                        </p>
                        <p className="text-xs text-slate-600">{effectiveSummary}</p>
                        <p className="text-xs text-slate-400">
                          {signInEnabled ? t.overrideAppliedNotice : t.tenantDefaultAppliedNotice}
                          {t.savedAfterConfirmSuffix}
                        </p>
                      </div>
                      {weaker ? (
                        <Alert variant="destructive">{t.weakerThanDefaultWarning}</Alert>
                      ) : null}
                    </div>
                  )
                })()}
              </section>
            ) : null}

            <div className="flex justify-end gap-2 border-t border-slate-200 pt-5">
              <Button
                variant="outline"
                nativeButton={false}
                render={<a href={detailURL(app.id)} />}
              >
                {t.cancel}
              </Button>
              <Button type="submit" disabled={saving || !form.data}>
                {saving ? t.saving : t.save}
              </Button>
            </div>
          </form>
        </Card>

        {detail.oidc?.client_secret_rotatable ? (
          <Card className="p-6" role="region" aria-labelledby="client-secret-management-heading">
            <ClientSecretRotationPanel
              applicationID={app.id}
              csrfToken={csrfToken}
              initialCredentials={detail.oidc.secret_credentials}
              onError={setError}
            />
          </Card>
        ) : null}

        {app.kind !== 'service' ? (
          <Card className="p-6" id="assignments">
            <AssignmentManager appID={app.id} csrfToken={csrfToken} onError={setError} />
          </Card>
        ) : null}

        {app.kind !== 'service' ? (
          <Card className="p-6">
            <CategoryManager app={app} csrfToken={csrfToken} onError={setError} />
          </Card>
        ) : null}
      </div>
    </AdminShell>
  )
}
