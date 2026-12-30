import type { ApplicationTemplate, ApplicationTemplateInput } from '../../types'
import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useEffect, useMemo, useState } from 'react'
import { createApplicationFromTemplate, listApplicationTemplates } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import {
  type FieldSchema,
  formSchema,
  requiredText,
  requiredUrl,
  rule,
  text,
  useFormValidation,
} from '../../lib/form'
import { applicationCreateURL } from '../../lib/applicationNavigation'
import { useDictionary, useLocale } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { detailURL, messageOf, SectionTitle } from './AdminApplicationsShared'
import { applicationTemplatesDictionary } from './ApplicationTemplates.i18n'

type Dictionary = (typeof applicationTemplatesDictionary)['en']

// DNS_LABEL はサーバーの dns_label の形式（REQ-APPLICATION-021）と同じ規則である。
const DNS_LABEL = /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$/

function inputSchema(input: ApplicationTemplateInput, t: Dictionary): FieldSchema<string> {
  if (input.format === 'dns_label') {
    return rule(requiredText(63), (value) =>
      DNS_LABEL.test(value) ? undefined : { kind: 'message', text: t.dnsLabelInvalid },
    )
  }
  return requiredUrl({ https: true, noFragment: true }, LENGTH.uri)
}

// fillTemplate は雛形の {key} を入力で置き換えた、作成する値の見本を作る。未入力の欄は {key} のまま残す。
function fillTemplate(pattern: string, values: Record<string, string>): string {
  return pattern.replace(/\{([^{}]*)\}/g, (placeholder, key: string) => {
    const value = values[key]?.trim()
    return value ? value : placeholder
  })
}

type LoadState =
  | { status: 'loading' }
  | { status: 'error' }
  | { status: 'missing' }
  | { status: 'ready'; template: ApplicationTemplate }

// AdminApplicationTemplateCreatePage は、統合テンプレートと連携先の値から SAML のアプリケーションを作る
// （REQ-APPLICATION-021）。作成する設定と確認の状況を、送る前に示す。
export function AdminApplicationTemplateCreatePage({
  csrfToken,
  actorUsername,
  templateID,
}: {
  csrfToken: string
  actorUsername?: string
  templateID: string
}) {
  const t = useDictionary(applicationTemplatesDictionary)
  const [state, setState] = useState<LoadState>({ status: 'loading' })

  useEffect(() => {
    let active = true
    listApplicationTemplates()
      .then((templates) => {
        if (!active) return
        const template = templates.find(
          (candidate) => candidate.id === templateID && candidate.kind === 'template',
        )
        setState(template ? { status: 'ready', template } : { status: 'missing' })
      })
      .catch(() => {
        if (active) setState({ status: 'error' })
      })
    return () => {
      active = false
    }
  }, [templateID])

  return (
    <AdminShell
      active="applications"
      actorUsername={actorUsername}
      title={state.status === 'ready' ? state.template.name : t.templateCreateHeading}
      description={t.templateCreateHeading}
      actions={
        <Button variant="outline" nativeButton={false} render={<a href={applicationCreateURL()} />}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToCreate}
        </Button>
      }
    >
      {state.status === 'loading' ? (
        <p className="text-sm text-slate-500" role="status">
          {t.catalogLoading}
        </p>
      ) : null}
      {state.status === 'error' ? (
        <Alert variant="destructive">{t.templateLoadFailed}</Alert>
      ) : null}
      {state.status === 'missing' ? (
        <Alert variant="destructive">{t.templateNotFound}</Alert>
      ) : null}
      {state.status === 'ready' ? (
        <TemplateForm csrfToken={csrfToken} template={state.template} />
      ) : null}
    </AdminShell>
  )
}

function TemplateForm({
  csrfToken,
  template,
}: {
  csrfToken: string
  template: ApplicationTemplate
}) {
  const t = useDictionary(applicationTemplatesDictionary)
  const { locale } = useLocale()
  const [name, setName] = useState('')
  const [inputs, setInputs] = useState<Record<string, string>>(() =>
    Object.fromEntries(template.inputs.map((input) => [input.key, ''])),
  )
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  // 入力の欄はテンプレートごとに違うので、欄の名前を文字列のキーとして扱う。
  const schema = useMemo(() => {
    const shape: Record<string, FieldSchema<string>> = { name: text(LENGTH.name) }
    for (const input of template.inputs) shape[input.key] = inputSchema(input, t)
    return formSchema(shape)
  }, [template, t])
  const form = useFormValidation(schema, { name, ...inputs })
  const saml = template.saml

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!form.data) {
      form.revealAll()
      return
    }
    setSaving(true)
    setError('')
    try {
      const values: Record<string, string> = {}
      for (const input of template.inputs) values[input.key] = inputs[input.key]?.trim() ?? ''
      const result = await createApplicationFromTemplate(csrfToken, {
        template_id: template.id,
        name: name.trim() || undefined,
        inputs: values,
      })
      window.location.assign(detailURL(result.application.id))
    } catch (cause) {
      setError(messageOf(cause, t.createFailed))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Card className="w-full admin-form overflow-hidden">
      <form onSubmit={submit} className="flex flex-col">
        <div className="grid gap-6 p-6">
          {error ? <Alert variant="destructive">{error}</Alert> : null}
          <section className="grid gap-1">
            <p className="text-sm text-slate-700">{template.description[locale]}</p>
            <p className="text-xs text-slate-500">{template.publisher}</p>
          </section>

          <section className="grid gap-1.5 border-t border-slate-200 pt-5">
            <Label htmlFor="template-app-name" optional>
              {t.nameFieldLabel}
            </Label>
            <Input
              id="template-app-name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              placeholder={template.name}
              {...form.fieldProps('name')}
            />
            <FieldError form={form} name="name" />
            <p className="text-xs text-slate-500">{t.nameFieldHelp}</p>
          </section>

          <section className="grid gap-4 border-t border-slate-200 pt-5">
            <SectionTitle>{t.connectionSectionHeading}</SectionTitle>
            {template.inputs.map((input) => {
              const id = `template-input-${input.key}`
              return (
                <div key={input.key} className="grid gap-1.5">
                  <Label htmlFor={id} required>
                    {input.label[locale]}
                  </Label>
                  <Input
                    id={id}
                    value={inputs[input.key] ?? ''}
                    onChange={(event) =>
                      setInputs((current) => ({ ...current, [input.key]: event.target.value }))
                    }
                    placeholder={input.example}
                    className={input.format === 'https_url' ? 'font-mono text-xs' : undefined}
                    required
                    {...form.fieldProps(input.key)}
                  />
                  <FieldError form={form} name={input.key} />
                  <p className="text-xs text-slate-500">{input.help[locale]}</p>
                </div>
              )
            })}
          </section>

          {saml ? (
            <section className="grid gap-3 border-t border-slate-200 pt-5">
              <SectionTitle>{t.previewSectionHeading}</SectionTitle>
              <dl className="grid gap-2 text-sm sm:grid-cols-[max-content_1fr] sm:gap-x-4">
                <dt className="text-slate-500">{t.entityIdLabel}</dt>
                <dd className="break-all font-mono text-xs">
                  {fillTemplate(saml.entity_id, inputs)}
                </dd>
                <dt className="text-slate-500">{t.acsUrlLabel}</dt>
                <dd className="break-all font-mono text-xs">
                  {fillTemplate(saml.acs_url, inputs)}
                </dd>
                {saml.launch_url ? (
                  <>
                    <dt className="text-slate-500">{t.launchUrlLabel}</dt>
                    <dd className="break-all font-mono text-xs">
                      {fillTemplate(saml.launch_url, inputs)}
                    </dd>
                  </>
                ) : null}
                <dt className="text-slate-500">{t.nameIdLabel}</dt>
                <dd className="break-all font-mono text-xs">
                  {saml.name_id_source} ({saml.name_id_format})
                </dd>
                <dt className="text-slate-500">{t.claimsLabel}</dt>
                <dd>
                  {saml.rules.length === 0 ? (
                    <span className="text-xs text-slate-500">{t.noClaims}</span>
                  ) : (
                    <ul className="grid gap-0.5 font-mono text-xs">
                      {saml.rules.map((claim) => (
                        <li key={claim.claim_type} className="break-all">
                          {claim.claim_type} ←{' '}
                          {claim.source_key ?? claim.fixed_value ?? claim.source}
                        </li>
                      ))}
                    </ul>
                  )}
                </dd>
              </dl>
              {saml.sign_response ? (
                <p className="text-xs text-slate-500">{t.signResponseOn}</p>
              ) : null}
            </section>
          ) : null}

          <section className="grid gap-2 border-t border-slate-200 pt-5">
            <SectionTitle>{t.verificationSectionHeading}</SectionTitle>
            <p className="text-sm text-slate-700">
              {template.verification === 'live' ? t.verificationLive : t.verificationDocumentation}
            </p>
            <p className="text-xs text-slate-500">
              {t.verifiedAtLabel}: {template.verified_at}
            </p>
            <div className="grid gap-0.5 text-xs">
              <span className="text-slate-500">{t.sourcesLabel}</span>
              <ul className="grid gap-0.5">
                {template.sources.map((source) => (
                  <li key={source} className="break-all">
                    <a
                      href={source}
                      target="_blank"
                      rel="noreferrer"
                      className="text-blue-700 underline"
                    >
                      {source}
                    </a>
                  </li>
                ))}
              </ul>
            </div>
          </section>
        </div>
        <div className="flex justify-end gap-2 border-t border-slate-200 bg-slate-50 px-6 py-4">
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={applicationCreateURL()} />}
          >
            {t.backToCreate}
          </Button>
          <Button type="submit" disabled={saving}>
            {saving ? t.creating : t.create}
          </Button>
        </div>
      </form>
    </Card>
  )
}
