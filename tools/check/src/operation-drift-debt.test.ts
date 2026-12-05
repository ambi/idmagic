import { expect, it } from 'bun:test'
import { addedOperationDriftDebt, compareOperationDriftDebt } from './operation-drift-debt.ts'

it('rejects new gaps and stale allowances even when the number of gaps stays the same', () => {
  expect(
    compareOperationDriftDebt(
      ['Create request-type-not-found', 'List response-not-a-literal'],
      [{ message: 'D3 List: fields differ' }],
      { gaps: ['Create response-not-a-literal', 'List response-not-a-literal'], findings: [] },
    ),
  ).toEqual([
    'fail  new analysis gap: Create request-type-not-found',
    'fail  remove stale analysis gap from debt: Create response-not-a-literal',
    'fail  D3 List: fields differ',
  ])
})

it('requires drift allowances to be removed as the findings disappear', () => {
  expect(
    compareOperationDriftDebt([], [], { gaps: [], findings: ['D3 List: fields differ'] }),
  ).toEqual(['fail  remove stale drift finding from debt: D3 List: fields differ'])
})

it('rejects an addition even when the new gap is added to the debt file', () => {
  const base = { gaps: ['Get route-not-found'], findings: [] }
  expect(addedOperationDriftDebt({ gaps: [], findings: [] }, base)).toEqual([])
  expect(
    addedOperationDriftDebt({ gaps: ['Create request-type-not-found'], findings: [] }, base),
  ).toEqual([
    'fail  cannot add to tools/check/operation-drift-debt.json: Create request-type-not-found',
  ])
})
