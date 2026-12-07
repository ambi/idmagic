import { tenantURL } from '../../api'
import { CopyableValue } from '../../components/CopyableValue'
import { useDictionary } from '../../lib/i18n'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'

// 接続の準備は保存済みの登録から案内し、未保存のフォームや評価用の秘密を配布しない。
// マネージド型は IdMagic の公開 URL を (REQ-OAUTH2-100)、セルフホスト型は Gateway を公開する
// URL である resource を示す (REQ-OAUTH2-102)。
export function McpConnectionGuide({ server }: { server: McpResourceServer }) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const hosting = server.hosting

  return (
    <section className="mt-4 flex flex-col gap-3 text-sm" aria-label={t.connectionGuide}>
      <h3 className="font-semibold">{t.connectionGuide}</h3>
      <CopyableValue
        id="result-public-url"
        value={server.resource}
        copyLabel={t.copy.replace('{label}', t.publicURL)}
      />
      {hosting ? (
        <p>{t.connectionProtocol}</p>
      ) : (
        <>
          <p>{t.selfHostedConnectionURL}</p>
          <p>{t.selfHostedConnectionModes}</p>
        </>
      )}
      <ol className="list-decimal space-y-2 pl-5">
        <li>
          {hosting ? t.connectionPublish : t.selfHostedConnectionPublish}{' '}
          <a
            className="text-blue-700 underline"
            href={tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(server.id)}/access`)}
          >
            {t.accessTitle}
          </a>
        </li>
        {hosting?.authentication === 'token_vault' ? (
          <li>
            {t.connectionVault}{' '}
            <a className="text-blue-700 underline" href={tenantURL('/account/connections')}>
              {t.connectionServices}
            </a>
            <p className="mt-1 break-all font-mono text-xs">
              {t.connectorID}: {hosting.connector_id}
            </p>
          </li>
        ) : null}
        <li>{t.connectionAuthorize}</li>
      </ol>
      {hosting ? <p className="text-xs text-slate-600">{t.connectionUnsupported}</p> : null}
      <p className="text-xs text-slate-600">{t.connectionCredentials}</p>
    </section>
  )
}
