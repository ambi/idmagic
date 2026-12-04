import { type FormEvent, useState } from 'react'
import {
  AuthenticationAPIError,
  getTenantDefaultSignInPolicy,
  listAdminGroups,
  listAdminUsers,
  registerMicrosoft365Application,
  tenantURL,
  type EntraFederationDomainDetail,
} from '../../api'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useDictionary, useLocale } from '../../lib/i18n'
import { localizedErrorMessage } from '../../lib/i18n/errorMessage'
import type { SignInRule } from '../../types'
import { adminApplicationsDictionary } from '../admin-applications/AdminApplicationsPage.i18n'
import { summarizeSignInRule } from '../admin-applications/AdminApplicationsShared'
import { adminEntraFederationDictionary } from './AdminEntraFederationPage.i18n'

type Subject = { type: 'user' | 'group'; id: string; name: string }

export function Microsoft365Registration({
  csrfToken,
  detail,
  onRegistered,
}: {
  csrfToken: string
  detail: EntraFederationDomainDetail
  onRegistered: (id: string) => void
}) {
  const t = useDictionary(adminEntraFederationDictionary)
  const applications = useDictionary(adminApplicationsDictionary)
  const { locale } = useLocale()
  const [applicationID, setApplicationID] = useState(detail.application_id)
  const [subjects, setSubjects] = useState<Subject[] | null>(null)
  const [rules, setRules] = useState<SignInRule[]>([])
  const [selected, setSelected] = useState<Subject[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  if (applicationID) {
    return (
      <Button
        variant="outline"
        nativeButton={false}
        render={<a href={tenantURL(`/admin/applications/${encodeURIComponent(applicationID)}`)} />}
      >
        {t.manageMicrosoft365}
      </Button>
    )
  }
  const domains = detail.profile.domains.map((domain) => domain.domain)

  async function start() {
    setError('')
    setBusy(true)
    try {
      const [users, groups, policy] = await Promise.all([
        listAdminUsers({ all: true }),
        listAdminGroups({ all: true }),
        getTenantDefaultSignInPolicy(),
      ])
      setRules(policy.policy.rules)
      setSubjects([
        ...users.map(
          (user): Subject => ({ type: 'user', id: user.id, name: user.preferred_username }),
        ),
        ...groups.map((group): Subject => ({ type: 'group', id: group.id, name: group.name })),
      ])
    } catch (cause) {
      setError(registrationError(cause))
    } finally {
      setBusy(false)
    }
  }

  function registrationError(cause: unknown) {
    return cause instanceof AuthenticationAPIError
      ? localizedErrorMessage(locale, cause.code, cause.message)
      : t.registrationFailed
  }

  async function register(event: FormEvent) {
    event.preventDefault()
    setError('')
    setBusy(true)
    try {
      const result = await registerMicrosoft365Application(
        csrfToken,
        domains,
        selected.map((subject) => ({ subject_type: subject.type, subject_id: subject.id })),
      )
      setApplicationID(result.application_id)
      onRegistered(result.application_id)
    } catch (cause) {
      setError(registrationError(cause))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card className="grid gap-3 p-4">
      <p className="text-sm">{t.registrationHint}</p>
      {subjects === null ? (
        <div>
          <Button type="button" onClick={() => void start()} disabled={busy}>
            {t.registerMicrosoft365}
          </Button>
        </div>
      ) : (
        <form onSubmit={register} className="grid gap-3">
          <p className="text-sm">{t.registrationScope}</p>
          <ul className="list-disc pl-5 text-sm">
            {domains.map((domain) => (
              <li key={domain}>{domain}</li>
            ))}
          </ul>
          <h3 className="text-sm font-medium">{t.defaultPolicy}</h3>
          {rules.length > 0 ? (
            <ul className="list-disc pl-5 text-sm">
              {rules.map((rule) => (
                <li key={rule.rule_id}>{summarizeSignInRule(rule, applications)}</li>
              ))}
            </ul>
          ) : (
            <p className="text-sm">{t.noPolicyRules}</p>
          )}
          <p className="text-sm">{t.activeSignInPolicyHint}</p>
          <label className="grid gap-1 text-sm">
            {applications.targetFieldLabel}
            <select
              value=""
              className="rounded-md border border-slate-300 bg-white p-2"
              onChange={(event) => {
                const subject = subjects.find(
                  (candidate) => subjectKey(candidate) === event.target.value,
                )
                if (subject) setSelected([...selected, subject])
              }}
            >
              <option value="">{applications.selectPlaceholder}</option>
              {subjects
                .filter((candidate) => !selected.includes(candidate))
                .map((subject) => (
                  <option key={subjectKey(subject)} value={subjectKey(subject)}>
                    {subject.name}
                  </option>
                ))}
            </select>
          </label>
          <ul className="grid gap-1">
            {selected.map((subject) => (
              <li
                key={subjectKey(subject)}
                className="flex items-center justify-between gap-4 text-sm"
              >
                {subject.name}
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setSelected(selected.filter((item) => item !== subject))}
                >
                  {t.removeInitialAssignment}
                </Button>
              </li>
            ))}
          </ul>
          <p className="text-sm">{t.registrationImpact}</p>
          <div>
            <Button type="submit" disabled={busy || selected.length === 0}>
              {t.confirmRegistration}
            </Button>
          </div>
        </form>
      )}
      {error ? <Alert variant="destructive">{error}</Alert> : null}
    </Card>
  )
}

function subjectKey(subject: Subject) {
  return `${subject.type}:${subject.id}`
}
