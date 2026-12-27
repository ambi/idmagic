import type { ListEntraFederationDomainsHttpResponse } from '../../types'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { entraDomainURL } from '../admin-entra-federation/entraNavigation'
import type { AdminApplicationsDictionary } from './AdminApplicationsPage.i18n'
import { editURL } from './AdminApplicationsShared'

// Microsoft365DeletionBlocked は、連携したドメインが残る Microsoft Entra ID のアプリを削除できない理由と、
// 先に行う解除と、一時的に止めるための無効化を案内する（REQ-APPLICATION-019）。
export function Microsoft365DeletionBlocked({
  applicationID,
  federation,
  onDismiss,
  t,
}: {
  applicationID: string
  federation?: ListEntraFederationDomainsHttpResponse
  onDismiss: () => void
  t: AdminApplicationsDictionary
}) {
  return (
    <Alert
      variant="destructive"
      className="grid gap-2"
      data-testid="microsoft-365-deletion-blocked"
    >
      <p>{t.microsoft365DeletionBlocked}</p>
      {federation && federation.domains.length > 0 ? (
        <ul className="flex flex-wrap gap-x-3 gap-y-1">
          {federation.domains.map(({ domain }) => (
            <li key={domain}>
              <a className="font-semibold underline" href={entraDomainURL(applicationID, domain)}>
                {domain}
              </a>
            </li>
          ))}
        </ul>
      ) : null}
      <p>
        {t.microsoft365DisableInstead}{' '}
        <a className="font-semibold underline" href={editURL(applicationID)}>
          {t.edit}
        </a>
      </p>
      <div>
        <Button variant="outline" onClick={onDismiss}>
          {t.close}
        </Button>
      </div>
    </Alert>
  )
}
