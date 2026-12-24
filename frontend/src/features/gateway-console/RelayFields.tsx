import type { ReactNode } from 'react'
import { FieldError } from '../../components/FieldError'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import type { UpstreamOAuthConnector } from '../../types'
import { RestOperationsEditor } from './RestOperationsEditor'
import {
  chooseService,
  type ConnectorForm,
  connectorService,
  CUSTOM_SERVICE,
  type Dictionary,
  type RelayForm,
  type RelayValidation,
  selectedConnectorID,
  selectedTemplate,
  splitScopes,
  templateService,
} from './relayForm'
import { serviceTemplates } from './serviceTemplates'
import { ToolRulesFields } from './ToolRulesFields'

type FieldsProps = {
  form: RelayForm
  validation: RelayValidation
  onChange: (next: RelayForm) => void
  connectors: UpstreamOAuthConnector[]
  // editing は保存済みの MCP サーバーの編集を表す。外部サービスを新しく登録できるのは追加のときだけである。
  editing: boolean
  t: Dictionary
}

// RelayFields は中継先の URL、認証、公開するツールの入力で、追加と編集の画面が共有する
// (REQ-OAUTH2-140、REQ-UPSTREAMOAUTH-019)。
export function RelayFields({ form, validation, onChange, connectors, editing, t }: FieldsProps) {
  return (
    <>
      <div className="flex flex-col gap-1.5 md:col-span-2">
        <Label htmlFor="upstream-url" required>
          {t.upstreamURL}
        </Label>
        <Input
          id="upstream-url"
          type="url"
          value={form.upstreamURL}
          required
          onChange={(event) => onChange({ ...form, upstreamURL: event.target.value })}
          {...validation.fieldProps('upstreamURL')}
        />
        <FieldError form={validation} name="upstreamURL" />
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="upstream-authentication">{t.authentication}</Label>
        <Select
          id="upstream-authentication"
          value={form.authentication}
          onValueChange={(next) =>
            onChange({ ...form, authentication: next as RelayForm['authentication'] })
          }
          options={[
            { value: 'token_exchange', label: t.authenticationToken },
            { value: 'upstream_oauth', label: t.authenticationOAuth },
          ]}
        />
        <p className="text-xs leading-5 text-slate-500">
          {form.authentication === 'upstream_oauth'
            ? t.authenticationOAuthHelp
            : editing
              ? t.authenticationTokenEditHelp
              : t.authenticationTokenHelp}
        </p>
      </div>
      {form.authentication === 'upstream_oauth' ? (
        <ServiceFields
          form={form}
          validation={validation}
          onChange={onChange}
          connectors={connectors}
          editing={editing}
          t={t}
        />
      ) : null}
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="upstream-type">{t.upstreamType}</Label>
        <Select
          id="upstream-type"
          value={form.rest ? 'rest' : 'mcp'}
          options={[
            { value: 'mcp', label: t.upstreamTypeMcp },
            { value: 'rest', label: 'REST API' },
          ]}
          onValueChange={(value) =>
            onChange({ ...form, rest: value === 'rest' ? { openapi: '', tools: [] } : undefined })
          }
        />
      </div>
      {form.rest ? (
        <div className="flex flex-col gap-1.5 md:col-span-2">
          <RestOperationsEditor
            rest={form.rest}
            rules={form.rules}
            onChange={(rest, rules) => onChange({ ...form, rest, rules })}
          />
          <FieldError form={validation} name="rest" />
        </div>
      ) : null}
      <ToolRulesFields
        rules={form.rules}
        fixedNames={form.rest !== undefined}
        onChange={(rules) => onChange({ ...form, rules })}
        t={t}
      />
    </>
  )
}

// ServiceFields は登録済みの外部サービス、テンプレート、カスタムを一つの選択欄で選ばせ、その選択で要る欄だけを
// 示す (REQ-UPSTREAMOAUTH-019)。
function ServiceFields({ form, validation, onChange, connectors, editing, t }: FieldsProps) {
  const template = selectedTemplate(form.service)
  const custom = form.service === CUSTOM_SERVICE
  const registered = selectedConnectorID(form)
  const setup = {
    google: t.templateGoogle,
    microsoft: t.templateMicrosoft,
    slack: t.templateSlack,
    github: t.templateGithub,
    box: t.templateBox,
  }
  const choose = (service: string) => {
    const connector = connectors.find((item) => connectorService(item.id) === service)
    onChange(
      connector
        ? { ...form, service, connector: connectorForm(connector) }
        : chooseService(form, service),
    )
  }
  const field = (
    name: keyof ConnectorForm,
    label: string,
    options: { type?: string; optional?: boolean; help?: ReactNode } = {},
  ) => (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={`service-${name}`} required={!options.optional} optional={options.optional}>
        {label}
      </Label>
      <Input
        id={`service-${name}`}
        type={options.type ?? 'text'}
        autoComplete={name === 'clientSecret' ? 'new-password' : 'off'}
        required={!options.optional}
        value={form.connector[name]}
        onChange={(event) =>
          onChange({ ...form, connector: { ...form.connector, [name]: event.target.value } })
        }
        {...validation.fieldProps(name as Exclude<keyof ConnectorForm, 'authMethod'>)}
      />
      <FieldError form={validation} name={name as Exclude<keyof ConnectorForm, 'authMethod'>} />
      {options.help ? <p className="text-xs leading-5 text-slate-500">{options.help}</p> : null}
    </div>
  )
  // 登録済みの外部サービスは、追加では値を入力させず、編集では資格情報とスコープを更新させる。
  const credentials = template || custom || (editing && registered)
  return (
    <fieldset className="grid gap-4 rounded-md border p-4 md:col-span-2 md:grid-cols-2">
      <legend className="px-1 text-sm font-medium">{t.service}</legend>
      <div className="flex flex-col gap-1.5 md:col-span-2">
        <Label htmlFor="service" required>
          {t.serviceChoice}
        </Label>
        <Select
          id="service"
          value={form.service}
          onValueChange={choose}
          className="max-w-md"
          options={[
            { value: '', label: t.serviceUnselected },
            ...connectors.map((item) => ({
              value: connectorService(item.id),
              label: editing ? item.name : t.serviceRegistered.replace('{name}', item.name),
            })),
            ...(editing
              ? []
              : [
                  ...serviceTemplates.map((item) => ({
                    value: templateService(item.key),
                    label: item.name,
                  })),
                  { value: CUSTOM_SERVICE, label: t.serviceCustom },
                ]),
          ]}
        />
        <FieldError form={validation} name="service" />
        <p className="text-xs leading-5 text-slate-500">
          {template
            ? setup[template.key]
            : custom
              ? t.serviceCustomHelp
              : editing
                ? t.serviceEditHelp
                : t.serviceHelp}
        </p>
      </div>
      {credentials ? (
        <>
          {field('clientId', t.clientId)}
          {field('clientSecret', t.clientSecret, {
            type: 'password',
            optional: editing,
            help: editing ? t.clientSecretKeep : undefined,
          })}
        </>
      ) : null}
      {custom ? (
        <>
          {field('authorizationEndpoint', t.authorizationEndpoint, { type: 'url' })}
          {field('tokenEndpoint', t.tokenEndpoint, { type: 'url' })}
          {field('revocationEndpoint', t.revocationEndpoint, { type: 'url', optional: true })}
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="service-auth-method">{t.clientAuthentication}</Label>
            <Select
              id="service-auth-method"
              value={form.connector.authMethod}
              onValueChange={(next) =>
                onChange({
                  ...form,
                  connector: { ...form.connector, authMethod: next as ConnectorForm['authMethod'] },
                })
              }
              options={[
                { value: 'client_secret_basic', label: t.clientAuthenticationBasic },
                { value: 'client_secret_post', label: t.clientAuthenticationPost },
              ]}
            />
          </div>
        </>
      ) : null}
      {credentials ? (
        <div className="md:col-span-2">{field('scopes', t.serviceScopes, { optional: true })}</div>
      ) : null}
      {template || custom ? (
        <p className="text-xs leading-5 text-slate-500 md:col-span-2">{t.redirectURLLater}</p>
      ) : null}
    </fieldset>
  )
}

/** 登録済みの外部サービスを入力の形にする。シークレットは応答に現れないので空にする。 */
export function connectorForm(connector: UpstreamOAuthConnector): ConnectorForm {
  return {
    authorizationEndpoint: connector.authorization_endpoint,
    tokenEndpoint: connector.token_endpoint,
    revocationEndpoint: connector.revocation_endpoint ?? '',
    authMethod: connector.token_endpoint_auth_method,
    clientId: connector.client_id,
    clientSecret: '',
    scopes: connector.allowed_scopes.join(' '),
  }
}

/** 外部サービスの設定のうち、編集で変わった項目。変わっていなければ undefined を返す。 */
export function connectorChange(form: ConnectorForm, connector: UpstreamOAuthConnector) {
  const clientID = form.clientId.trim()
  const scopes = splitScopes(form.scopes)
  const change = {
    ...(clientID !== connector.client_id ? { client_id: clientID } : {}),
    ...(form.clientSecret ? { client_secret: form.clientSecret } : {}),
    ...(scopes.join(' ') !== connector.allowed_scopes.join(' ') ? { allowed_scopes: scopes } : {}),
  }
  return Object.keys(change).length > 0 ? change : undefined
}
