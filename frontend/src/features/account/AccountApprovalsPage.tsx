import { IconChecklist, IconCheck, IconX } from '@tabler/icons-react'
import { useState } from 'react'
import {
  AuthenticationAPIError,
  decideMyApprovalRequest,
  type AccountApprovalRequest,
} from '../../api'
import { AccountShell } from '../../components/AccountShell'
import { ImpactDisclaimer, PermissionImpact } from '../../components/PermissionImpact'
import { StepUpCancelledError, useStepUpGuard } from '../../components/StepUpDialog'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { useDictionary, useFormatters } from '../../lib/i18n'
import { cn } from '../../lib/utils'
import { accountApprovalsDictionary } from './AccountApprovalsPage.i18n'

// APPROVED_OPERATION_TYPE は、Gateway の承認が求める組み込みの認可詳細の種類である。
const APPROVED_OPERATION_TYPE = 'idmagic_approved_operation'

export function AccountApprovalsPage({
  csrfToken,
  username,
  approvalRequests: initial,
  isAdmin,
  focusRequestId,
}: {
  csrfToken: string
  username: string
  approvalRequests: AccountApprovalRequest[]
  isAdmin: boolean
  focusRequestId?: string
}) {
  const t = useDictionary(accountApprovalsDictionary)
  const [approvalRequests, setApprovalRequests] = useState(initial)
  const [pending, setPending] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const { guard, dialog } = useStepUpGuard()

  async function handleDecision(request: AccountApprovalRequest, decision: 'approve' | 'deny') {
    setPending(request.id)
    setError('')
    setNotice('')
    try {
      await guard(() => decideMyApprovalRequest(csrfToken, request.id, decision))
      setApprovalRequests((current) => current.filter((item) => item.id !== request.id))
      const message = decision === 'approve' ? t.approved : t.denied
      setNotice(message.replace('{name}', request.client_name))
    } catch (cause) {
      if (cause instanceof StepUpCancelledError) return
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.failed)
    } finally {
      setPending('')
    }
  }

  return (
    <>
      <AccountApprovalsPresentation
        username={username}
        approvalRequests={approvalRequests}
        isAdmin={isAdmin}
        focusRequestId={focusRequestId}
        pending={pending}
        error={error}
        notice={notice}
        onDismissNotice={() => setNotice('')}
        onDecision={handleDecision}
      />
      {dialog}
    </>
  )
}

export function AccountApprovalsPresentation({
  username,
  approvalRequests,
  isAdmin,
  pending,
  error,
  notice,
  onDismissNotice,
  onDecision,
  focusRequestId,
}: {
  username: string
  approvalRequests: AccountApprovalRequest[]
  isAdmin: boolean
  focusRequestId?: string
  pending: string
  error: string
  notice: string
  onDismissNotice: () => void
  onDecision: (request: AccountApprovalRequest, decision: 'approve' | 'deny') => void
}) {
  const t = useDictionary(accountApprovalsDictionary)
  const { formatDateTimeWithSeconds } = useFormatters()
  const formatDateTime = (value: string) => {
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? value : formatDateTimeWithSeconds(date)
  }
  // 承認の URL が名指した承認リクエストを先頭に置く。本人宛の保留中になければ、判断できないことを示す。
  const focused = approvalRequests.find((request) => request.id === focusRequestId)
  const ordered = focused
    ? [focused, ...approvalRequests.filter((request) => request.id !== focused.id)]
    : approvalRequests

  return (
    <AccountShell
      active="approvals"
      username={username}
      isAdmin={isAdmin}
      title={t.title}
      description={t.description}
    >
      <Toast message={notice} onDismiss={onDismissNotice} />
      {error ? <Alert variant="destructive">{error}</Alert> : null}

      {focusRequestId && !focused ? (
        <Card className="p-4">
          <p className="text-sm text-slate-600">{t.requestUnavailable}</p>
        </Card>
      ) : null}

      {approvalRequests.length === 0 ? (
        <Card className="flex flex-col items-center gap-2 p-10 text-center">
          <IconChecklist size={28} className="text-slate-300" aria-hidden="true" />
          <p className="text-sm text-slate-500">{t.empty}</p>
        </Card>
      ) : (
        <div className="grid gap-4">
          {ordered.map((request) => (
            <Card
              key={request.id}
              role="article"
              aria-current={request.id === focused?.id ? 'true' : undefined}
              className={cn('grid gap-4 p-5', request.id === focused?.id && 'ring-2 ring-sky-500')}
            >
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p className="text-xs font-medium uppercase tracking-wide text-slate-500">
                    {t.requestedBy}
                  </p>
                  <h2 className="mt-1 text-base font-semibold text-slate-900">
                    {request.client_name}
                  </h2>
                  {request.agent_name ? (
                    <p className="mt-1 text-sm text-slate-600">
                      {t.agent}: {request.agent_name}
                    </p>
                  ) : null}
                  {request.resource_server_name ? (
                    <p className="mt-1 text-sm text-slate-600">
                      {t.resourceServer}: {request.resource_server_name}
                    </p>
                  ) : null}
                </div>
                <p className="text-xs text-slate-500">
                  {t.expires.replace('{date}', formatDateTime(request.expires_at))}
                </p>
              </div>

              {request.binding_message ? (
                <div className="rounded-md border border-amber-200 bg-amber-50 p-3">
                  <p className="text-xs font-semibold text-amber-900">{t.bindingMessage}</p>
                  <p className="mt-1 text-sm text-amber-950">{request.binding_message}</p>
                </div>
              ) : null}

              {request.scopes.length ? (
                <div>
                  <p className="text-xs font-semibold text-slate-700">{t.scopes}</p>
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {request.scopes.map((scope) => (
                      <div
                        key={scope}
                        className="rounded-md bg-slate-100 px-2 py-0.5 font-mono text-xs text-slate-700"
                      >
                        {scope}
                        <PermissionImpact impact={request.scope_hints?.[scope]} />
                      </div>
                    ))}
                  </div>
                </div>
              ) : null}

              {request.authorization_details?.length ? (
                <div>
                  <p className="text-xs font-semibold text-slate-700">{t.details}</p>
                  {Array.from(
                    new Set(request.authorization_details.map((detail) => detail.type)),
                  ).map((type) => (
                    <div key={type}>
                      <p>{type}</p>
                      {/* 承認の対象のツールの変更度は Gateway の申告として出所を示す (REQ-OAUTH2-098)。 */}
                      {type === APPROVED_OPERATION_TYPE && request.declared_tool_changes ? (
                        <>
                          <p className="text-xs text-slate-600">{t.declaredByGateway}</p>
                          <PermissionImpact
                            impact={{ changes: request.declared_tool_changes, personal_data: null }}
                          />
                        </>
                      ) : (
                        <PermissionImpact impact={request.detail_impacts?.[type]} />
                      )}
                    </div>
                  ))}
                  <pre className="mt-2 max-h-64 overflow-auto rounded-md bg-slate-950 p-3 text-xs text-slate-100">
                    {JSON.stringify(request.authorization_details, null, 2)}
                  </pre>
                </div>
              ) : null}

              {request.tool_name ? (
                <div>
                  <p className="text-xs font-semibold text-slate-700">{t.tool}</p>
                  <p className="font-mono text-xs">{request.tool_name}</p>
                </div>
              ) : null}
              <ImpactDisclaimer />
              <div className="flex justify-end gap-2 border-t border-slate-100 pt-4">
                <Button
                  type="button"
                  variant="destructive"
                  disabled={pending === request.id}
                  onClick={() => onDecision(request, 'deny')}
                >
                  <IconX aria-hidden="true" />
                  {pending === request.id ? t.deciding : t.deny}
                </Button>
                <Button
                  type="button"
                  disabled={pending === request.id}
                  onClick={() => onDecision(request, 'approve')}
                >
                  <IconCheck aria-hidden="true" />
                  {pending === request.id ? t.deciding : t.approve}
                </Button>
              </div>
            </Card>
          ))}
        </div>
      )}
    </AccountShell>
  )
}
