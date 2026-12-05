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
  { module: 'identity-management', backend: 'backend/idmanagement' },
  { module: 'tenancy', backend: 'backend/tenancy' },
  { module: 'api-tokens', backend: 'backend/apitoken' },
  { module: 'application', backend: 'backend/application' },
  // SignInPolicy の実装も、識別子を維持した Application の公開契約に照合する。
  { module: 'application', backend: 'backend/signinpolicy' },
  { module: 'audit', backend: 'backend/audit' },
  { module: 'authentication', backend: 'backend/authentication' },
  { module: 'authorization', backend: 'backend/accesscontrol' },
  { module: 'claim-mapping', backend: 'backend/claimmapping' },
  { module: 'data-keys', backend: 'backend/datakeys' },
  { module: 'identity-governance', backend: 'backend/idgovernance' },
  { module: 'jobs', backend: 'backend/jobs' },
  { module: 'oauth2', backend: 'backend/oauth2' },
  { module: 'provisioning', backend: 'backend/provisioning' },
  { module: 'saml', backend: 'backend/saml' },
  { module: 'seeding', backend: 'backend/seeding' },
  { module: 'sharedsignals', backend: 'backend/sharedsignals' },
  { module: 'signing-keys', backend: 'backend/signingkeys' },
  { module: 'sourcing', backend: 'backend/sourcing' },
  { module: 'system', backend: 'backend/shared/spec' },
  { module: 'token-vault', backend: 'backend/tokenvault' },
  { module: 'workloadidentity', backend: 'backend/workloadidentity' },
  { module: 'ws-federation', backend: 'backend/wsfederation' },
]

/** 導入時点の違反の一覧。モジュールごとに持ち、減る方向にしか動かさない。 */
const DEBT = 'tools/check/unspecified-vocabulary-debt.json'
const RETURNED_PROBLEM_DEBT = 'tools/check/returned-problem-debt.json'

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
    for (const path of await snapshot.files(`spec/modules/${module}`, [])) {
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
  for (const path of await snapshot.files('spec/modules')) {
    if (!path.endsWith('.tsp')) continue
    const module = path.split('/')[2]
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

  const debt: Record<string, VocabularyDebt> = snapshot.exists(RETURNED_PROBLEM_DEBT)
    ? JSON.parse(await snapshot.read(RETURNED_PROBLEM_DEBT))
    : {}
  const lines: string[] = []
  let terms = 0
  for (const module of [...new Set([...used.keys(), ...Object.keys(debt)])].sort()) {
    const operations = used.get(module) ?? new Map<string, string[]>()
    const found: UnspecifiedTerm[] = [...operations.keys()]
      .filter((code) => !declared.get(module)?.has(code))
      .sort()
      .map((name) => ({ kind: 'error', name }))
    terms += operations.size
    const { fresh, stale } = compareWithDebt(found, debt[module] ?? { errors: [], events: [] })
    lines.push(
      ...fresh.map(
        ({ name }) =>
          `fail  ${module}: Problem Details code ${name} is not declared (${operations.get(name)?.join(', ')})`,
      ),
      ...stale.map(
        ({ name }) =>
          `fail  ${module}: remove ${name} from ${RETURNED_PROBLEM_DEBT}; it is declared or no longer written`,
      ),
    )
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
