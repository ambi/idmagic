import type { GroupImportResult } from '../../types'
import {
  applyAdminGroupImport,
  getAdminGroupImport,
  previewAdminGroups,
  tenantURL,
} from '../../api'
import { CsvImportPage } from '../../components/CsvImportPage'
import { IrreversibleImportCounts } from '../../components/CsvImportResult'
import { Alert } from '../../components/ui/alert'
import { useDictionary } from '../../lib/i18n'
import { adminGroupsDictionary } from './AdminGroupsPage.i18n'

type Dictionary = typeof adminGroupsDictionary.ja

// テンプレートは export と同じ import 互換列を、同じ並びで持つ。lifecycle_action は
// 常に空で出力されるため、テンプレートでも空のままにする。
const TEMPLATE =
  'id,name,description,email,membership_type,roles,dynamic_rule_expression,dynamic_rule_enabled,lifecycle_action,created_at,updated_at\n'

const EMPTY_RESULT: GroupImportResult = {
  source_sha256: '',
  total_rows: 0,
  created_rows: 0,
  updated_rows: 0,
  unchanged_rows: 0,
  deleted_rows: 0,
  deleted_memberships: 0,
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
    missing_identifier: t.importErrorMissingIdentifier,
    duplicate_target: t.importErrorDuplicateTarget,
    duplicate_name: t.importErrorDuplicateName,
    identifier_mismatch: t.importErrorIdentifierMismatch,
    target_not_found: t.importErrorTargetNotFound,
    source_managed: t.importErrorSourceManaged,
    immutable_membership_type: t.importErrorImmutableMembershipType,
    invalid_membership_type: t.importErrorInvalidMembershipType,
    invalid_roles: t.importErrorInvalidRoles,
    invalid_email: t.invalidEmailError,
    invalid_attribute: t.invalidAttributeError,
    invalid_dynamic_rule: t.importErrorInvalidDynamicRule,
    invalid_lifecycle_action: t.importErrorInvalidLifecycleAction,
    conflicting_lifecycle_action: t.importErrorConflictingLifecycleAction,
    invalid_group: t.importErrorInvalidGroup,
    apply_failed: t.importErrorApplyFailed,
  }
}

function columnLabels(t: Dictionary): Record<string, string> {
  return {
    name: t.groupNameLabel,
    description: t.descriptionLabel,
    email: t.emailLabel,
    roles: t.rolesLabel,
  }
}

export function AdminGroupImportPage({
  csrfToken,
  actorUsername,
}: {
  csrfToken: string
  actorUsername?: string
}) {
  const t = useDictionary(adminGroupsDictionary)
  const errors = errorMessages(t)
  const columns = columnLabels(t)
  const changed = (result: GroupImportResult) => String(result.created_rows + result.updated_rows)
  const deletion = (message: string, result: GroupImportResult) =>
    message
      .replace('{groups}', String(result.deleted_rows))
      .replace('{memberships}', String(result.deleted_memberships))
  return (
    <CsvImportPage<GroupImportResult>
      t={t}
      actorUsername={actorUsername}
      target={{
        active: 'groups',
        title: t.importGroups,
        description: t.importGroupsDescription,
        instructions: (
          <>
            <p>{t.importInstructions}</p>
            <p className="mt-1">{t.importImmutableFieldNotice}</p>
            <p className="mt-1 font-semibold text-amber-800">{t.importDeleteNotice}</p>
            <p className="mt-2 text-xs text-slate-600">{t.importTransferPolicyNotice}</p>
            <p className="text-xs text-slate-600">{t.importSplitNotice}</p>
          </>
        ),
        back: {
          href: tenantURL('/admin/groups'),
          ariaLabel: t.backToGroupListAria,
          label: t.backToGroupList,
        },
        fileInputId: 'group-import-csv-file',
        template: { fileName: 'group-import-template.csv', content: TEMPLATE },
        preview: (file) => previewAdminGroups(csrfToken, file),
        apply: (previewJobId) => applyAdminGroupImport(csrfToken, previewJobId),
        load: getAdminGroupImport,
        emptyResult: EMPTY_RESULT,
        applicableRows: (result) =>
          result.created_rows + result.updated_rows + result.unchanged_rows + result.deleted_rows,
        counts: (result) => [
          { label: t.importTotalRows, value: result.total_rows },
          { label: t.importCreatedRows, value: result.created_rows },
          { label: t.importUpdatedRows, value: result.updated_rows },
          { label: t.importUnchangedRows, value: result.unchanged_rows },
          { label: t.importRejectedRows, value: result.rejected_rows },
        ],
        irreversible: (result) => (
          <IrreversibleImportCounts
            heading={t.importDeletionHeading}
            items={[
              { label: t.importDeletedRows, value: result.deleted_rows },
              { label: t.importDeletedMemberships, value: result.deleted_memberships },
            ]}
          />
        ),
        successNotice: (result) => (
          <>
            <Alert variant="success">
              {t.importApplySuccessNotice.replace('{count}', changed(result))}
            </Alert>
            {result.deleted_rows > 0 && (
              <Alert variant="destructive">{deletion(t.importApplyDeletedNotice, result)}</Alert>
            )}
          </>
        ),
        confirmation: (result) => ({
          title: t.applyImportConfirmTitle,
          description: t.applyImportConfirmDescription.replace('{count}', changed(result)),
          warning:
            result.deleted_rows > 0
              ? {
                  message: deletion(t.applyImportConfirmDeleteWarning, result),
                  acknowledgement: t.applyImportConfirmDeleteAcknowledge,
                }
              : undefined,
        }),
        errorMessage: (code) => errors[code] ?? code,
        columnLabel: (column = '') => columns[column] ?? column,
      }}
    />
  )
}
