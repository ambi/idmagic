import { AccountShell } from '../../components/AccountShell'
import { ApiTokensTab } from '../../components/ApiTokensTab'
import { apiTokensDictionary } from '../../components/ApiTokensTab.i18n'
import { useDictionary } from '../../lib/i18n'

export function AccountApiTokensPage({
  csrfToken,
  username,
  isAdmin,
  create = false,
}: {
  csrfToken: string
  username: string
  isAdmin: boolean
  create?: boolean
}) {
  const t = useDictionary(apiTokensDictionary)
  return (
    <AccountShell
      active="api-tokens"
      username={username}
      isAdmin={isAdmin}
      title={create ? t.newTokenHeading : t.personalTokensHeading}
    >
      <ApiTokensTab csrfToken={csrfToken} personal screen={create ? 'create' : 'list'} />
    </AccountShell>
  )
}
