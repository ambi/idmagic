import type { GroupMembershipImportResult } from '../../types'
import {
  applyAdminGroupMemberImport,
  getAdminGroupMemberImport,
  previewAdminGroupMembers,
  tenantURL,
} from '../../api'
import { CsvImportPage } from '../../components/CsvImportPage'
import { IrreversibleImportCounts } from '../../components/CsvImportResult'
import { Alert } from '../../components/ui/alert'
import { useDictionary } from '../../lib/i18n'
import { adminGroupsDictionary } from './AdminGroupsPage.i18n'

type Dictionary = typeof adminGroupsDictionary.ja

// テンプレートは export と同じ import 互換列を、同じ並びで持つ。membership_state は
// export が常に present を書くため、テンプレートでも present を置く。
const TEMPLATE =
  'group_id,group_name,user_id,preferred_username,membership_state,source,created_at\n'

const EMPTY_RESULT: GroupMembershipImportResult = {
  source_sha256: '',
  group_id: '',
  total_rows: 0,
  added_rows: 0,
  removed_rows: 0,
  unchanged_rows: 0,
  rejected_rows: 0,
  error_total: 0,
}

// 安定コードだけを訳し、未知のコードはバックエンドが返したまま見せる。
function errorMessages(t: Dictionary): Record<string, string> {
  return {
    csv_too_large: t.importErrorCsvTooLarge,
    too_many_rows: t.importErrorTooManyRows,
    field_too_large: t.importErrorFieldTooLarge,
    invalid_header: t.membershipImportErrorMissingStateColumn,
    invalid_csv: t.importErrorInvalidCsv,
    invalid_column_count: t.importErrorInvalidColumnCount,
    invalid_membership_state: t.membershipImportErrorInvalidMembershipState,
    missing_identifier: t.membershipImportErrorMissingIdentifier,
    duplicate_target: t.membershipImportErrorDuplicateTarget,
    identifier_mismatch: t.membershipImportErrorIdentifierMismatch,
    target_not_found: t.membershipImportErrorTargetNotFound,
    group_mismatch: t.membershipImportErrorGroupMismatch,
    dynamic_group: t.membershipImportErrorDynamicGroup,
    dynamic_membership: t.membershipImportErrorDynamicMembership,
    source_managed: t.membershipImportErrorSourceManaged,
    apply_failed: t.importErrorApplyFailed,
  }
}

function columnLabels(t: Dictionary): Record<string, string> {
  return {
    user_id: t.membershipColumnUserId,
    preferred_username: t.membershipColumnUsername,
    membership_state: t.membershipColumnState,
    group_id: t.membershipColumnGroupId,
    group_name: t.membershipColumnGroupName,
  }
}

// 対象グループは URL が決め、この画面はそれをそのまま運ぶ。
export function AdminGroupMemberImportPage({
  csrfToken,
  actorUsername,
  groupId,
}: {
  csrfToken: string
  actorUsername?: string
  groupId: string
}) {
  const t = useDictionary(adminGroupsDictionary)
  const errors = errorMessages(t)
  const columns = columnLabels(t)
  return (
    <CsvImportPage<GroupMembershipImportResult>
      t={t}
      actorUsername={actorUsername}
      target={{
        active: 'groups',
        title: t.importMembersTitle,
        description: t.importMembersDescription,
        instructions: (
          <>
            <p>{t.membershipImportInstructions}</p>
            <p className="mt-1">{t.membershipImportStateNotice}</p>
            <p className="mt-1 font-semibold text-amber-800">{t.membershipImportScopeNotice}</p>
            <p className="mt-2 text-xs text-slate-600">{t.membershipImportTransferPolicyNotice}</p>
            <p className="text-xs text-slate-600">{t.membershipImportSplitNotice}</p>
          </>
        ),
        back: {
          href: tenantURL(`/admin/groups/${encodeURIComponent(groupId)}`),
          ariaLabel: t.backToGroupDetailAria,
          label: t.backToGroupDetail,
        },
        fileInputId: 'group-member-import-csv-file',
        template: { fileName: 'group-member-import-template.csv', content: TEMPLATE },
        preview: (file) => previewAdminGroupMembers(csrfToken, groupId, file),
        apply: (previewJobId) => applyAdminGroupMemberImport(csrfToken, groupId, previewJobId),
        load: (jobId, cursor) => getAdminGroupMemberImport(groupId, jobId, cursor),
        emptyResult: EMPTY_RESULT,
        applicableRows: (result) => result.added_rows + result.removed_rows + result.unchanged_rows,
        counts: (result) => [
          { label: t.importTotalRows, value: result.total_rows },
          { label: t.membershipImportAddedRows, value: result.added_rows },
          { label: t.importUnchangedRows, value: result.unchanged_rows },
          { label: t.importRejectedRows, value: result.rejected_rows },
        ],
        // 解除は所属していた User の実効ロールを取り去る。
        irreversible: (result) => (
          <IrreversibleImportCounts
            heading={t.membershipImportReleaseHeading}
            items={[{ label: t.membershipImportRemovedRows, value: result.removed_rows }]}
            note={t.membershipImportReleaseNotice}
          />
        ),
        successNotice: (result) => (
          <Alert variant="success">
            {t.membershipImportApplySuccessNotice
              .replace('{added}', String(result.added_rows))
              .replace('{removed}', String(result.removed_rows))}
          </Alert>
        ),
        confirmation: (result) => ({
          title: t.membershipImportConfirmTitle,
          description: t.membershipImportConfirmDescription.replace(
            '{added}',
            String(result.added_rows),
          ),
          warning:
            result.removed_rows > 0
              ? {
                  message: t.membershipImportConfirmReleaseWarning.replace(
                    '{removed}',
                    String(result.removed_rows),
                  ),
                  acknowledgement: t.membershipImportConfirmReleaseAcknowledge,
                }
              : undefined,
        }),
        errorMessage: (code) => errors[code] ?? code,
        columnLabel: (column = '') => columns[column] ?? column,
      }}
    />
  )
}
