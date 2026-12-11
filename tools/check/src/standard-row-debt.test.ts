import { describe, expect, it } from 'bun:test'
import { sentenceCount, verifyOneObligationPerRow } from './standard-row-debt.ts'

describe('sentenceCount', () => {
  it('counts sentences whether or not the last one ends with a full stop', () => {
    expect(sentenceCount('`resource` を受け付ける。')).toBe(1)
    expect(sentenceCount('受け付ける。拒否する。')).toBe(2)
    expect(sentenceCount('受け付ける。拒否する')).toBe(2)
    expect(sentenceCount('')).toBe(0)
  })
})

describe('verifyOneObligationPerRow', () => {
  const row = (id: string, sentences: number, file = 'a/standards.md') => ({
    file,
    line: 7,
    id,
    sentences,
  })

  it('accepts one-sentence rows and recorded debt that has not grown', () => {
    expect(
      verifyOneObligationPerRow([row('A', 1), row('B', 3)], { 'a/standards.md#B': 3 }),
    ).toEqual([])
  })

  it('rejects a new multi-sentence row so each obligation gets its own ID', () => {
    expect(verifyOneObligationPerRow([row('A', 2)], {})).toEqual([
      'a/standards.md:7: A states 2 sentences; a standard row states one obligation, so split it into rows with their own IDs',
    ])
  })

  it('keys debt by document, since the same ID can appear in two modules', () => {
    expect(
      verifyOneObligationPerRow([row('B', 1), row('B', 3, 'b/standards.md')], {
        'b/standards.md#B': 3,
      }),
    ).toEqual([])
  })

  it('rejects debt that grew', () => {
    expect(verifyOneObligationPerRow([row('B', 4)], { 'a/standards.md#B': 3 })).toEqual([
      'a/standards.md:7: B grew from 3 to 4 sentences; split it instead of adding to it',
    ])
  })

  it('makes the ledger shrink when a row is split or removed', () => {
    expect(
      verifyOneObligationPerRow([row('B', 2), row('C', 1)], {
        'a/standards.md#B': 3,
        'a/standards.md#C': 2,
        'a/standards.md#D': 2,
      }),
    ).toEqual([
      'a/standards.md:7: B now states 2 sentences; lower a/standards.md#B to 2 in tools/check/standard-row-debt.json',
      'a/standards.md:7: C states one sentence now; remove a/standards.md#C from tools/check/standard-row-debt.json',
      'tools/check/standard-row-debt.json: a/standards.md#D is no longer a standard row; remove it',
    ])
  })
})
