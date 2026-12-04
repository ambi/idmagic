import { describe, expect, test } from 'bun:test'
import { exitCode, judge } from './verdict'

describe('judge', () => {
  test('accepting what should be accepted matches', () => {
    expect(judge({ want: 'accept' }, { got: 'accept', detail: '' })).toBe('match')
  })

  test('rejecting what should be accepted is a mismatch unless a known violation names the reason', () => {
    const known = { workItem: 'wi-1', reason: /no Signature parameter/ }
    expect(judge({ want: 'accept' }, { got: 'reject', detail: 'Invalid signature' }, known)).toBe(
      'mismatch',
    )
    expect(
      judge(
        { want: 'accept' },
        { got: 'reject', detail: 'The query string has no Signature parameter' },
        known,
      ),
    ).toBe('known-violation')
  })

  test('a rejection for another reason than the expected one is a mismatch', () => {
    const expectation = { want: 'reject', reason: /Invalid signature/ } as const
    expect(judge(expectation, { got: 'reject', detail: 'Invalid signature' })).toBe('match')
    expect(judge(expectation, { got: 'reject', detail: 'audience mismatch' })).toBe('mismatch')
    expect(judge(expectation, { got: 'accept', detail: '' })).toBe('mismatch')
  })

  test('a check that could not be set up is reported apart from the judgments', () => {
    expect(judge({ want: 'accept' }, { got: 'harness-error', detail: 'no NameID' })).toBe(
      'harness-error',
    )
  })
})

describe('exitCode', () => {
  test('separates setup failures from mismatched judgments', () => {
    expect(exitCode(['match', 'known-violation'])).toBe(0)
    expect(exitCode(['match', 'mismatch'])).toBe(1)
    expect(exitCode(['mismatch', 'harness-error'])).toBe(3)
  })
})
