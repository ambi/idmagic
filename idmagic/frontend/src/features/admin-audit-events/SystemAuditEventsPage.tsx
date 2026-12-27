import type {
  AdminAuditEventResponse,
  AuditEventSearchOptionsResponse,
  IPDataSource,
} from '../../types'
import {
  type AdminAuditEventsSearchParams,
  listSystemAuditEvents,
  systemAuditExports,
} from '../../api'
import { IPDataAttribution } from '../../components/IPDataAttribution'
import { SystemShell } from '../../components/SystemShell'
import type { PageNavigationData } from '../../components/ui/page-navigation'
import { useDictionary } from '../../lib/i18n'
import { adminAuditEventsDictionary } from './AdminAuditEventsPage.i18n'
import { AuditEventsBrowser } from './AuditEventsBrowser'

// SystemAuditEventsPage はシステムコンソールの監査ログ画面。範囲は全テナントに固定され、
// 切り替える UI を持たない。検索、ページング、エクスポートはいずれも専用のシステム API を
// 呼ぶ (REQ-AUDIT-007 / REQ-SYSTEM-020)。
export function SystemAuditEventsPage({
  csrfToken = '',
  actorUsername,
  events,
  pagination,
  previousCursor = null,
  nextCursor,
  search,
  searchOptions,
  onSearch,
  onPage,
  cursorReset = false,
  initialError,
  ipDataSources = [],
}: {
  csrfToken?: string
  actorUsername?: string
  events: AdminAuditEventResponse[]
  pagination?: Omit<PageNavigationData, 'nextCursor' | 'previousCursor'>
  previousCursor?: string | null
  nextCursor: string | null
  search?: AdminAuditEventsSearchParams
  searchOptions?: AuditEventSearchOptionsResponse
  onSearch?: (search: AdminAuditEventsSearchParams) => void
  onPage?: (cursor: string | null) => void
  cursorReset?: boolean
  initialError?: string
  ipDataSources?: IPDataSource[]
}) {
  const t = useDictionary(adminAuditEventsDictionary)
  return (
    <SystemShell
      active="audit-events"
      actorUsername={actorUsername}
      title={t.systemPageTitle}
      description={t.systemPageDescription}
    >
      <AuditEventsBrowser
        events={events}
        pagination={pagination}
        previousCursor={previousCursor}
        nextCursor={nextCursor}
        search={search}
        searchOptions={searchOptions}
        listEvents={listSystemAuditEvents}
        exportClient={systemAuditExports}
        csrfToken={csrfToken}
        onSearch={onSearch}
        onPage={onPage}
        cursorReset={cursorReset}
        initialError={initialError}
      />
      <IPDataAttribution sources={ipDataSources} />
    </SystemShell>
  )
}
