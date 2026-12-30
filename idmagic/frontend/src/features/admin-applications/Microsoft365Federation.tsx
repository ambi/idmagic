import type { ListEntraFederationDomainsHttpResponse } from '../../types'
import { IconKey, IconPlus, IconWorldShare } from '@tabler/icons-react'
import { useState } from 'react'
import { EntraVerificationStatusBadge } from '../../components/EntraVerificationStatusBadge'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { UnassignedEntraWarning } from '../../components/UnassignedEntraWarning'
import {
  entraDomainAddURL,
  entraDomainURL,
  takeMicrosoft365ApplicationNotice,
} from '../../lib/entraNavigation'
import { useDictionary } from '../../lib/i18n'
import { xmlFederationKeyURL } from '../../lib/xmlFederationNavigation'
import { microsoft365FederationDictionary } from './Microsoft365Federation.i18n'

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
  const t = useDictionary(microsoft365FederationDictionary)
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
