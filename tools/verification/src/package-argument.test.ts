import { expect, test } from 'bun:test'
import { packageArgumentError } from './package-argument.ts'

const directories = new Set(['idmagic/saml', 'mcpgateway/internal/cli'])
const check = (argument: string) =>
  packageArgumentError(argument, 'example', (path) => directories.has(path))

test('リポジトリのルートからのパスと import パスを受け付ける', () => {
  for (const argument of [
    './idmagic/saml',
    './idmagic/saml/',
    './idmagic/saml/...',
    'example/idmagic/saml',
    'example/idmagic/saml/...',
    './...',
  ])
    expect(check(argument)).toBeUndefined()
})

test('存在しないパスには、ソースツリーを補った候補を示す', () => {
  expect(check('./saml/...')).toContain('did you mean ./idmagic/saml/...?')
  expect(check('./internal/cli')).toContain('did you mean ./mcpgateway/internal/cli?')
  expect(check('./missing')).toContain('./missing')
  expect(check('./missing')).not.toContain('did you mean')
})

test('テスト名などパスでない引数には、引数の順と正しい形を示す', () => {
  const error = check('TestSignIn')
  expect(error).toContain('TestSignIn')
  expect(error).toContain('the package comes first')
  expect(error).toContain('./idmagic/')
  expect(check('idmagic/saml')).toContain('did you mean ./idmagic/saml?')
})
