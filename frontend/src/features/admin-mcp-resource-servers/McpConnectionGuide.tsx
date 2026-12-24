import { tenantURL } from '../../api'
import { CopyableValue } from '../../components/CopyableValue'
import { gatewayURLOf } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { detailURL } from './AdminMcpResourceServersShared'

// McpConnectionGuide は保存済みの登録から、使い始めるまでの手順を案内する。管理コンソールとゲートウェイ
// コンソールが共有する (REQ-OAUTH2-100、REQ-OAUTH2-102)。ゲートウェイの資格情報は示さない。
export function McpConnectionGuide({
  server,
  inGatewayConsole = false,
}: {
  server: McpResourceServer
  // inGatewayConsole は、その MCP サーバーのゲートウェイの画面に置くことを表し、同じ画面へのリンクを省く。
  inGatewayConsole?: boolean
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const hosting = server.hosting
  const selfHosted = server.gateway_hosting === 'self_hosted'
  const managed = server.gateway_hosting === 'managed'
  const gateway = inGatewayConsole ? undefined : gatewayURLOf(server)
  const oauth = hosting?.authentication === 'upstream_oauth'

  return (
    <section className="flex flex-col gap-3 text-sm" aria-label={t.connectionGuide}>
      <h3 className="font-semibold">{t.connectionGuide}</h3>
      <CopyableValue
        id="result-public-url"
        value={server.resource}
        copyLabel={t.copy.replace('{label}', t.publicURL)}
      />
      {selfHosted ? <p>{t.selfHostedConnectionURL}</p> : null}
      <ol className="list-decimal space-y-2 pl-5">
        {(managed && !server.gateway_aggregation) || selfHosted ? (
          <li>{t.connectionTools}</li>
        ) : null}
        <li>
          {server.gateway_aggregation ? t.connectionAggregation : t.connectionPublish}{' '}
          <a className="text-blue-700 underline" href={detailURL(server.id)}>
            {t.accessTitle}
          </a>
        </li>
        {oauth ? (
          <li>
            {t.connectionVault}{' '}
            <a className="text-blue-700 underline" href={tenantURL('/account/connections')}>
              {t.connectionServices}
            </a>
          </li>
        ) : null}
        <li>{t.connectionAuthorize}</li>
      </ol>
      {managed || selfHosted ? (
        <details className="text-xs leading-5 text-slate-600">
          <summary className="cursor-pointer">{t.connectionConditions}</summary>
          <ul className="mt-2 list-disc space-y-1 pl-5">
            <li>{managed ? t.connectionProtocol : t.selfHostedConnectionModes}</li>
            {managed ? <li>{t.connectionUnsupported}</li> : null}
            <li>{t.connectionCredentials}</li>
            {oauth ? (
              <li className="break-all">
                {t.connectorLabel}: {hosting.connector_id}
              </li>
            ) : null}
          </ul>
        </details>
      ) : null}
      {gateway ? (
        <a className="underline" href={gateway}>
          {t.openInGateway}
        </a>
      ) : null}
    </section>
  )
}
