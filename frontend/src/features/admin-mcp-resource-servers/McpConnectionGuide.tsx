import { tenantURL } from '../../api'
import { CopyableValue } from '../../components/CopyableValue'
import { useDictionary } from '../../lib/i18n'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'

// 接続の準備は保存済みの登録から案内し、未保存のフォームやゲートウェイの資格情報を配布しない。
// マネージド型は IdMagic の公開 URL を (REQ-OAUTH2-100)、セルフホスト型は Gateway を公開する
// URL である resource を示す (REQ-OAUTH2-102)。
export function McpConnectionGuide({ server }: { server: McpResourceServer }) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const hosting = server.hosting
  const selfHosted = server.gateway_hosting === 'self_hosted' || !!server.client_id
  const managed = server.gateway_hosting === 'managed' || !!hosting

  return (
    <section className="mt-4 flex flex-col gap-3 text-sm" aria-label={t.connectionGuide}>
      <h3 className="font-semibold">{t.connectionGuide}</h3>
      <CopyableValue
        id="result-public-url"
        value={server.resource}
        copyLabel={t.copy.replace('{label}', t.publicURL)}
      />
      {managed ? (
        <p>{t.connectionProtocol}</p>
      ) : selfHosted ? (
        <>
          <p>{t.selfHostedConnectionURL}</p>
          <p>{t.selfHostedConnectionModes}</p>
        </>
      ) : null}
      <ol className="list-decimal space-y-2 pl-5">
        <li>
          {managed
            ? t.connectionPublish
            : selfHosted
              ? t.selfHostedConnectionPublish
              : t.directConnectionPublish}{' '}
          <a
            className="text-blue-700 underline"
            href={tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(server.id)}`)}
          >
            {t.accessTitle}
          </a>
        </li>
        {hosting?.authentication === 'upstream_oauth' ? (
          <li>
            {t.connectionVault}{' '}
            <a className="text-blue-700 underline" href={tenantURL('/account/connections')}>
              {t.connectionServices}
            </a>
            <p className="mt-1 break-all font-mono text-xs">
              {t.connectorLabel}: {hosting.connector_id}
            </p>
          </li>
        ) : null}
        <li>{t.connectionAuthorize}</li>
      </ol>
      {managed ? <p className="text-xs text-slate-600">{t.connectionUnsupported}</p> : null}
      {(managed || selfHosted) && (
        <p className="text-xs text-slate-600">{t.connectionCredentials}</p>
      )}
      {server.gateway_id && (
        <a className="underline" href={tenantURL(`/admin/mcp-gateways/${server.gateway_id}`)}>
          {t.gatewayName} / {server.gateway_path}
        </a>
      )}
    </section>
  )
}
