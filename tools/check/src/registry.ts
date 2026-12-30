import { checkAdminScopes } from './check-admin-scopes.ts'
import { checkAgentGuidance } from './check-agent-guidance.ts'
import { checkApiCompat, checkPublishedApiCompat } from './check-api-compat.ts'
import { checkBoundaries } from './check-boundaries.ts'
import { checkDocumentLayout } from './check-document-layout.ts'
import { checkContractDrift } from './check-contract-drift.ts'
import { checkOperationReferences } from './check-operation-references.ts'
import { checkDocuments } from './check-documents.ts'
import { checkExecutableExamples } from './check-executable-examples.ts'
import { checkEventContract } from './check-event-contract.ts'
import { checkFrontendImports } from './check-frontend-imports.ts'
import { checkLinks } from './check-links.ts'
import { checkPersistenceInvariants } from './check-persistence-invariants.ts'
import { checkPortalApiCalls } from './check-portal-api-calls.ts'
import { checkRawSql } from './check-raw-sql.ts'
import { checkSqlClock } from './check-sql-clock.ts'
import { checkSqlConcurrency } from './check-sql-concurrency.ts'
import { checkSchemaTables } from './check-schema-tables.ts'
import { checkSecurityControls } from './check-security-controls.ts'
import { checkSpecificationRules } from './check-specification-rules.ts'
import { checkStateMachines } from './check-state-machines.ts'
import { checkStatusDrift } from './check-status-drift.ts'
import { checkTerminology } from './check-terminology.ts'
import { checkTestInputs } from './check-test-inputs.ts'
import { checkUnspecifiedVocabulary } from './check-unspecified-vocabulary.ts'
import { checkVulnerabilitySuppressions } from './check-vulnerability-suppressions.ts'
import type { RepositoryCheck } from './runner.ts'

export const repositoryChecks: readonly RepositoryCheck[] = [
  { name: 'executable-examples', groups: ['all', 'spec'], run: checkExecutableExamples },
  { name: 'state-machines', groups: ['all', 'spec'], run: checkStateMachines },
  { name: 'documents', groups: ['all', 'spec'], run: checkDocuments },
  { name: 'specification-rules', groups: ['all', 'spec'], run: checkSpecificationRules },
  { name: 'document-layout', groups: ['all', 'spec'], run: checkDocumentLayout },
  { name: 'links', groups: ['all', 'docs'], run: checkLinks },
  { name: 'terminology', groups: ['all', 'docs'], run: checkTerminology },
  { name: 'boundaries', groups: ['all', 'boundary'], run: checkBoundaries },
  { name: 'raw-sql', groups: ['all', 'code'], run: checkRawSql },
  { name: 'portal-api-calls', groups: ['all', 'code'], run: checkPortalApiCalls },
  { name: 'frontend-imports', groups: ['all', 'code'], run: checkFrontendImports },
  { name: 'persistence-invariants', groups: ['all', 'code'], run: checkPersistenceInvariants },
  { name: 'sql-concurrency', groups: ['all', 'code'], run: checkSqlConcurrency },
  { name: 'sql-clock', groups: ['all', 'code'], run: checkSqlClock },
  { name: 'test-inputs', groups: ['all'], run: checkTestInputs },
  { name: 'agent-guidance', groups: ['all', 'docs'], run: checkAgentGuidance },
  { name: 'admin-scopes', groups: ['all', 'contract'], run: checkAdminScopes },
  { name: 'contract-drift', groups: ['all', 'contract'], run: checkContractDrift },
  { name: 'operation-references', groups: ['all', 'contract'], run: checkOperationReferences },
  { name: 'status-drift', groups: ['all', 'contract'], run: checkStatusDrift },
  { name: 'event-contract', groups: ['all', 'contract'], run: checkEventContract },
  { name: 'security-controls', groups: ['all', 'contract'], run: checkSecurityControls },
  { name: 'unspecified-vocabulary', groups: ['all', 'contract'], run: checkUnspecifiedVocabulary },
  { name: 'schema-tables', groups: ['all', 'boundary'], run: checkSchemaTables },
  {
    name: 'vulnerability-suppressions',
    groups: ['all'],
    run: checkVulnerabilitySuppressions,
  },
  { name: 'api-compat', groups: [], run: checkApiCompat },
  { name: 'published-api-compat', groups: ['all', 'contract'], run: checkPublishedApiCompat },
]

export function selectChecks(selectors: readonly string[]): RepositoryCheck[] {
  const requested = selectors.length === 0 ? ['all'] : selectors
  const selected = repositoryChecks.filter(
    (check) =>
      requested.includes(check.name) || check.groups.some((group) => requested.includes(group)),
  )
  const known = new Set(repositoryChecks.flatMap((check) => [check.name, ...check.groups]))
  const unknown = requested.filter((selector) => !known.has(selector))
  if (unknown.length > 0) throw new Error(`unknown check selector(s): ${unknown.join(', ')}`)
  return selected
}
