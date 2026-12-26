import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { repositoryGoFiles } from './repository-inputs.ts'
import type { CheckOutcome } from './runner.ts'
import { documentKind } from './specification-doc.ts'
import {
  collectReturnedProblemCodes,
  type OpenAPIDocument,
  responseProblemCodes,
} from './status-drift.ts'
import { declaredOperationIds } from './typespec-vocabulary.ts'
import {
  collectErrorCodes,
  collectEventTypes,
  compareWithDebt,
  findUnspecified,
  ruleTexts,
  type SpecifiedTexts,
  specifiedTexts,
  type UnspecifiedTerm,
  type VocabularyDebt,
} from './unspecified-vocabulary.ts'

/**
 * 検査するモジュール。誤検出の割合を確かめてから広げるので、要件の書き直しを終えたモジュールだけとする。
 * `backend` は、そのモジュールのドメインイベントを宣言する Go の木である。
 */
const MODULES = [
  { module: 'identity-management', backend: 'idmagic/idmanagement' },
  { module: 'tenancy', backend: 'idmagic/tenancy' },
  { module: 'api-tokens', backend: 'idmagic/apitoken' },
  { module: 'application', backend: 'idmagic/application' },
  // SignInPolicy の実装も、識別子を維持した Application の公開契約に照合する。
  { module: 'application', backend: 'idmagic/signinpolicy' },
  { module: 'audit', backend: 'idmagic/audit' },
  { module: 'authentication', backend: 'idmagic/authentication' },
  { module: 'authorization', backend: 'idmagic/accesscontrol' },
  { module: 'claim-mapping', backend: 'idmagic/claimmapping' },
  { module: 'data-keys', backend: 'idmagic/datakeys' },
  { module: 'identity-governance', backend: 'idmagic/idgovernance' },
  { module: 'jobs', backend: 'idmagic/jobs' },
  { module: 'oauth2', backend: 'idmagic/oauth2' },
  { module: 'provisioning', backend: 'idmagic/provisioning' },
  { module: 'saml', backend: 'idmagic/saml' },
  { module: 'seeding', backend: 'idmagic/seeding' },
  { module: 'sharedsignals', backend: 'idmagic/sharedsignals' },
  { module: 'signing-keys', backend: 'idmagic/signingkeys' },
  { module: 'sourcing', backend: 'idmagic/sourcing' },
  { module: 'system', backend: 'idmagic/shared/spec' },
  { module: 'upstream-oauth', backend: 'mcpgateway/internal/upstreamoauth' },
  { module: 'workloadidentity', backend: 'idmagic/workloadidentity' },
  { module: 'ws-federation', backend: 'idmagic/wsfederation' },
]

/** 導入時点の違反の一覧。モジュールごとに持ち、減る方向にしか動かさない。 */
const DEBT = 'tools/check/unspecified-vocabulary-debt.json'

/**
 * どのモジュールにも属さない共通の宣言を持つモジュール。共通のエラーは、各モジュールの経路へ
 * 同じ形で適用する保証なので、横断的なシナリオの Rule でも照合する。
 */
const COMMON = 'system'
const CROSS_MODULE_SCENARIOS = 'docs/modules/scenarios.feature.md'

export async function checkUnspecifiedVocabulary(
  snapshot: WorkspaceSnapshot,
): Promise<CheckOutcome> {
  const debts: Record<string, VocabularyDebt> = snapshot.exists(DEBT)
    ? JSON.parse(await snapshot.read(DEBT))
    : {}
  const crossModuleRules = snapshot.exists(CROSS_MODULE_SCENARIOS)
    ? ruleTexts(await snapshot.read(CROSS_MODULE_SCENARIOS))
    : []
  const lines: string[] = []
  let terms = 0
  for (const { module, backend } of MODULES) {
    const errors = new Map<string, string[]>()
    // UpstreamOAuth は公開契約を持たず、イベントだけを照合する。
    const contract = `spec/idmagic/modules/${module}`
    for (const path of snapshot.exists(contract) ? await snapshot.files(contract, []) : []) {
      if (!path.endsWith('.tsp')) continue
      for (const [code, models] of collectErrorCodes(await snapshot.read(path))) {
        errors.set(code, [...(errors.get(code) ?? []), ...models])
      }
    }
    const events = new Set<string>()
    for (const path of await snapshot.files(backend, ['vendor'])) {
      if (!path.endsWith('.go') || path.endsWith('_test.go')) continue
      for (const event of collectEventTypes(await snapshot.read(path))) events.add(event)
    }
    const texts: SpecifiedTexts = { requirements: [], transitions: [] }
    for (const path of await snapshot.files(`docs/modules/${module}`, [])) {
      if (documentKind(path) !== 'specification') continue
      const read = specifiedTexts(await snapshot.read(path))
      texts.requirements.push(...read.requirements)
      texts.transitions.push(...read.transitions)
    }
    if (module === COMMON) texts.requirements.push(...crossModuleRules)
    terms += errors.size + events.size
    const found = findUnspecified({ errors, events: [...events] }, texts)
    const { fresh, stale } = compareWithDebt(found, debts[module] ?? { errors: [], events: [] })
    lines.push(
      ...fresh.map(
        (term) => `fail  ${module}: ${describe(term)} appears in no requirement of the module`,
      ),
      ...stale.map(
        (term) =>
          `fail  ${module}: ${describe(term)} appears in a requirement now; remove it from ${DEBT}`,
      ),
    )
  }
  const returned = await checkReturnedProblems(snapshot)
  return {
    ok: lines.length === 0 && returned.ok,
    lines:
      lines.length > 0
        ? [...lines, ...returned.lines]
        : [
            `ok  ${terms} error code(s) and domain event(s) checked against the requirements`,
            ...returned.lines,
          ],
  }
}

async function checkReturnedProblems(snapshot: WorkspaceSnapshot): Promise<CheckOutcome> {
  const document = JSON.parse(
    await snapshot.read(await snapshot.generatedOpenApi()),
  ) as OpenAPIDocument
  const returned = collectReturnedProblemCodes(document, await repositoryGoFiles(snapshot))
  const moduleByOperation = new Map<string, string>()
  const declared = new Map<string, Set<string>>()
  for (const path of await snapshot.files('spec/idmagic/modules')) {
    if (!path.endsWith('.tsp')) continue
    const module = path.split('/')[3]
    if (!module) continue
    const source = await snapshot.read(path)
    for (const id of declaredOperationIds(source)) {
      const previous = moduleByOperation.get(id)
      if (previous && previous !== module) throw new Error(`Ambiguous TypeSpec operation ID ${id}`)
      moduleByOperation.set(id, module)
    }
    const codes = declared.get(module) ?? new Set<string>()
    for (const code of collectErrorCodes(source).keys()) codes.add(code)
    declared.set(module, codes)
  }

  const used = new Map<string, Map<string, string[]>>()
  for (const item of Object.values(document.paths ?? {})) {
    for (const operation of Object.values(item)) {
      if (!operation?.operationId) continue
      const owner = moduleByOperation.get(operation.operationId)
      if (!owner) throw new Error(`Cannot locate TypeSpec Context for ${operation.operationId}`)
      const codes = declared.get(owner) ?? new Set<string>()
      for (const response of Object.values(operation.responses ?? {})) {
        for (const code of responseProblemCodes(response, document) ?? []) codes.add(code)
      }
      declared.set(owner, codes)
      const operationsByCode = used.get(owner) ?? new Map<string, string[]>()
      for (const code of returned.get(operation.operationId) ?? []) {
        operationsByCode.set(code, [...(operationsByCode.get(code) ?? []), operation.operationId])
      }
      used.set(owner, operationsByCode)
    }
  }

  const lines: string[] = []
  let terms = 0
  for (const [module, operations] of [...used].sort(([a], [b]) => a.localeCompare(b))) {
    const codes = declared.get(module)
    terms += operations.size
    for (const [code, operationIds] of [...operations.entries()].sort(([a], [b]) =>
      a.localeCompare(b),
    )) {
      if (!codes?.has(code)) {
        lines.push(
          `fail  ${module}: Problem Details code ${code} is not declared (${operationIds.join(', ')})`,
        )
      }
    }
  }
  return {
    ok: lines.length === 0,
    lines:
      lines.length > 0
        ? lines
        : [`ok  ${terms} returned Problem Details code(s) checked by Context`],
  }
}

function describe(term: UnspecifiedTerm): string {
  return term.kind === 'error' ? `error code ${term.name}` : `domain event ${term.name}`
}
