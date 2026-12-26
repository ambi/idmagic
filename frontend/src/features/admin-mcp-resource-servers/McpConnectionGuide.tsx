import { CopyableValue } from '../../components/CopyableValue'
import { useDictionary } from '../../lib/i18n'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { detailURL } from './AdminMcpResourceServersShared'

// McpConnectionGuide は保存済みの登録から、使い始めるまでの手順を案内する (REQ-OAUTH2-119)。
export function McpConnectionGuide({ server }: { server: McpResourceServer }) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  return (
    <section className="flex flex-col gap-3 text-sm" aria-label={t.connectionGuide}>
      <h3 className="font-semibold">{t.connectionGuide}</h3>
      <CopyableValue
        id="result-public-url"
        value={server.resource}
        copyLabel={t.copy.replace('{label}', t.publicURL)}
      />
      <ol className="list-decimal space-y-2 pl-5">
        <li>
          {t.connectionPublish}{' '}
          <a className="text-blue-700 underline" href={detailURL(server.id)}>
            {t.accessTitle}
          </a>
        </li>
        <li>{t.connectionAuthorize}</li>
      </ol>
    </section>
  )
}
