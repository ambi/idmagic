import { describe, expect, it } from 'bun:test'
import { sentenceCount, verifyOneObligationPerRow } from './standard-rows.ts'

describe('sentenceCount', () => {
  it('最後の文が句点で終わるかによらず文を数える', () => {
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

  it('一文の行を受け付ける', () => {
    expect(verifyOneObligationPerRow([row('A', 1), row('B', 1, 'b/standards.md')])).toEqual([])
  })

  it('義務ごとに ID を分けるため、複数の文を持つ行をすべて拒否する', () => {
    expect(verifyOneObligationPerRow([row('A', 2), row('B', 1)])).toEqual([
      'a/standards.md:7: A states 2 sentences; a standard row states one obligation, so split it into rows with their own IDs',
    ])
  })
})
