import { describe, expect, it } from 'bun:test'
import { specCitingTests } from './citing-tests.ts'

const DECLARED = ['REQ-DEMO-001', 'EX-DEMO-001-01', 'EX-DEMO-001-02', 'RFC-DEMO-ONE']

describe('specCitingTests', () => {
  it('直上の //spec:covers が宣言済みの ID を引くテストだけを返す', () => {
    const source = [
      'package demo',
      '',
      '//spec:covers EX-DEMO-001-01: 返す値',
      'func TestStart(t *testing.T) {',
      '\tstart()',
      '}',
      '',
      '// EX-DEMO-001-02 は別のテストが担当する。',
      'func TestHelperFormatsNames(t *testing.T) {',
      '\tformat()',
      '}',
      '',
      '//spec:covers EX-DEMO-999-01: 宣言されていない ID',
      'func TestUndeclared(t *testing.T) {}',
      '',
      '// 標準要件を引く。',
      '//spec:covers RFC-DEMO-ONE: 署名の検証',
      'func FuzzVerify(f *testing.F) {}',
    ].join('\n')
    expect(specCitingTests(source, DECLARED)).toEqual(['TestStart', 'FuzzVerify'])
  })

  it('本体に ID の文字列リテラルを並べる表駆動テストを返す', () => {
    const source = [
      'func TestTable(t *testing.T) {',
      '\tcases := []struct{ id string }{',
      '\t\t{id: "EX-DEMO-001-01"},',
      '\t\t{id: "EX-DEMO-001-02"},',
      '\t}',
      '\t_ = cases',
      '}',
      '',
      'func TestLogsHeader(t *testing.T) {',
      '\tt.Log("Content-Type")',
      '}',
    ].join('\n')
    expect(specCitingTests(source, DECLARED)).toEqual(['TestTable'])
  })

  it('関数の外の表と、テストでない関数の中のリテラルを、どのテストの引用にも数えない', () => {
    const source = [
      'var cases = []string{"EX-DEMO-001-01"}',
      '',
      'func helper() string { return "EX-DEMO-001-02" }',
      '',
      'func (s *suite) TestMethod(t *testing.T) {',
      '\t_ = "EX-DEMO-001-01"',
      '}',
      '',
      'func TestUsesTable(t *testing.T) {',
      '\t_ = cases',
      '}',
    ].join('\n')
    expect(specCitingTests(source, DECLARED)).toEqual([])
  })

  it('前のテストの本体にある引用を、次のテストへ持ち越さない', () => {
    const source = [
      '//spec:covers EX-DEMO-001-01: 返す値',
      'func TestFirst(t *testing.T) {',
      '\t_ = "EX-DEMO-001-02"',
      '}',
      '',
      'func TestSecond(t *testing.T) {}',
    ].join('\n')
    expect(specCitingTests(source, DECLARED)).toEqual(['TestFirst'])
  })
})
