import type { UserImportResult } from '../../types'
import { applyAdminUserImport, getAdminUserImport, previewAdminUsers, tenantURL } from '../../api'
import { CsvImportPage } from '../../components/CsvImportPage'
import { Alert } from '../../components/ui/alert'
import { useDictionary } from '../../lib/i18n'
import { adminUsersDictionary } from './AdminUsersPage.i18n'

type Dictionary = typeof adminUsersDictionary.ja

const TEMPLATE =
  'id,preferred_username,name,given_name,family_name,email,email_verified,roles,required_actions,mfa_enrolled,status,created_at,updated_at\n'

const EMPTY_RESULT: UserImportResult = {
  source_sha256: '',
  total_rows: 0,
  created_rows: 0,
  updated_rows: 0,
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
    invalid_header: t.importErrorInvalidHeader,
    invalid_csv: t.importErrorInvalidCsv,
    invalid_column_count: t.importErrorInvalidColumnCount,
    required: t.importErrorRequired,
    duplicate_username: t.importErrorDuplicateUsername,
    invalid_email: t.importErrorInvalidEmail,
    username_conflict: t.importErrorUsernameConflict,
    source_managed: t.importErrorSourceManaged,
    identifier_mismatch: t.importErrorIdentifierMismatch,
    target_not_found: t.importErrorTargetNotFound,
    apply_failed: t.importErrorApplyFailed,
    invalid_user: t.importErrorInvalidUser,
  }
}

function columnLabels(t: Dictionary): Record<string, string> {
  return {
    preferred_username: t.username,
    email: t.emailFieldLabel,
    name: t.displayName,
    roles: t.rolesHeading,
    required_actions: t.requiredActionsHeading,
  }
}

export function AdminUserImportPage({
  csrfToken,
  actorUsername,
}: {
  csrfToken: string
  actorUsername?: string
}) {
  const t = useDictionary(adminUsersDictionary)
  const errors = errorMessages(t)
  const columns = columnLabels(t)
  const changed = (result: UserImportResult) => String(result.created_rows + result.updated_rows)
  return (
    <CsvImportPage<UserImportResult>
      t={t}
      actorUsername={actorUsername}
      target={{
        active: 'users',
        title: t.importUsers,
        description: t.importUsersDescription,
        instructions: (
          <>
            <p>{t.importInstructions}</p>
            <p className="mt-1 font-semibold text-slate-900">
              {t.importPasswordColumnRejectedNotice}
            </p>
            <p className="mt-2 text-xs text-slate-600">{t.importTransferPolicyNotice}</p>
            <p className="text-xs text-slate-600">{t.importSplitNotice}</p>
          </>
        ),
        back: {
          href: tenantURL('/admin/users'),
          ariaLabel: t.backToUserListAria,
          label: t.backToUserList,
        },
        fileInputId: 'import-csv-file',
        template: { fileName: 'user-import-template.csv', content: TEMPLATE },
        preview: (file) => previewAdminUsers(csrfToken, file),
        apply: (previewJobId) => applyAdminUserImport(csrfToken, previewJobId),
        load: getAdminUserImport,
        emptyResult: EMPTY_RESULT,
        applicableRows: (result) =>
          result.created_rows + result.updated_rows + result.unchanged_rows,
        counts: (result) => [
          { label: t.importTotalRows, value: result.total_rows },
          { label: t.importCreatedRows, value: result.created_rows },
          { label: t.importUpdatedRows, value: result.updated_rows },
          { label: t.importUnchangedRows, value: result.unchanged_rows },
          { label: t.importRejectedRows, value: result.rejected_rows },
        ],
        successNotice: (result) => (
          <Alert variant="success">
            {t.importApplySuccessNotice.replace('{count}', changed(result))}
          </Alert>
        ),
        confirmation: (result) => ({
          title: t.applyImportConfirmTitle,
          description: t.applyImportConfirmDescription.replace('{count}', changed(result)),
        }),
        errorMessage: (code) => errors[code] ?? code,
        columnLabel: (column = '') => columns[column] ?? column,
      }}
    />
  )
}
