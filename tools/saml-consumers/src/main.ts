// IdMagic が SP へ渡す SAML の出力を、node-saml（xml-crypto による署名の検証）の SP の処理で判定する。
// mise run test-saml-consumers から、TestExportOutputsForSAMLConsumers が書き出したディレクトリを
// 引数にして呼ぶ。手順と結果の読み方は docs/development/saml-consumers.md が定める。
//
// node-saml は IdMagic と XML の正規化と署名の実装を共有しないので、発行と検証が同じ思い込みを
// 持っていても、ここで食い違いが見つかる。期待は node-saml の判定ではなく一次資料の文面から書き、
// 括弧の中に節を示す。node-saml が一次資料より緩い点は、項目にしない（文書の「判定から外す点」）。

import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { InMemoryCacheProvider, SAML, ValidateInResponseTo } from '@node-saml/node-saml'
import nodeSamlPackage from '@node-saml/node-saml/package.json'
import {
  type Expectation,
  exitCode,
  judge,
  type KnownViolation,
  type Observation,
  type Verdict,
} from './verdict'

type Expectations = {
  idp_entity_id: string
  sp_entity_id: string
  acs_url: string
  slo_url: string
  relay_state: string
  name_id: string
  name_id_format: string
  certificate: string
  responses: { file: string; label: string; signed_response: boolean; authn_request_id: string }[]
  logout_request_id: string
  logout_response_query: string
}

class HarnessError extends Error {}

type SPOptions = {
  audience?: string
  idpIssuer?: string
  signedResponse: boolean
  // SP が送ったと記録している要求の ID。空なら、どの要求にも対応しない応答として扱う。
  pendingRequestIDs: string[]
}

const out = process.argv[2]
if (!out) {
  console.error('usage: bun run tools/saml-consumers/src/main.ts <output directory>')
  process.exit(3)
}
const expect: Expectations = JSON.parse(readFileSync(join(out, 'expectations.json'), 'utf8'))
const certificate = readFileSync(join(out, expect.certificate), 'utf8')

async function serviceProvider(options: SPOptions): Promise<SAML> {
  const cacheProvider = new InMemoryCacheProvider({})
  for (const id of options.pendingRequestIDs) {
    await cacheProvider.saveAsync(id, new Date().toISOString())
  }
  return new SAML({
    issuer: expect.sp_entity_id,
    audience: options.audience ?? expect.sp_entity_id,
    callbackUrl: expect.acs_url,
    logoutCallbackUrl: expect.slo_url,
    idpCert: certificate,
    idpIssuer: options.idpIssuer ?? expect.idp_entity_id,
    // 署名の置き場所は SP の設定で選ぶ。IdMagic の登録の sign_response と sign_assertion に合わせる。
    wantAuthnResponseSigned: options.signedResponse,
    wantAssertionsSigned: !options.signedResponse,
    validateInResponseTo: ValidateInResponseTo.always,
    rejectReplayedAssertions: true,
    cacheProvider,
  })
}

function same(what: string, want: unknown, got: unknown): void {
  if (want !== got) {
    throw new Error(`${what}: want ${JSON.stringify(want)}, got ${JSON.stringify(got)}`)
  }
}

async function observe(run: () => Promise<string>): Promise<Observation> {
  try {
    return { got: 'accept', detail: await run() }
  } catch (error) {
    const detail = error instanceof Error ? error.message : String(error)
    if (error instanceof HarnessError) return { got: 'harness-error', detail }
    return { got: 'reject', detail }
  }
}

function tamperNameID(samlResponse: string): string {
  const xml = Buffer.from(samlResponse, 'base64').toString('utf8')
  const pattern = new RegExp(`(<(?:\\w+:)?NameID\\b[^>]*>)${expect.name_id}<`)
  if (!pattern.test(xml)) throw new HarnessError('the NameID to tamper with was not found')
  return Buffer.from(xml.replace(pattern, '$1tampered-user<'), 'utf8').toString('base64')
}

async function processResponse(
  samlResponse: string,
  signedResponse: boolean,
  requestID: string,
  options: Partial<SPOptions> = {},
): Promise<string> {
  const sp = await serviceProvider({ signedResponse, pendingRequestIDs: [requestID], ...options })
  const { profile } = await sp.validatePostResponseAsync({ SAMLResponse: samlResponse })
  if (!profile) throw new Error('no profile')
  same('Issuer', expect.idp_entity_id, profile.issuer)
  same('InResponseTo', requestID, profile.inResponseTo)
  same('NameID', expect.name_id, profile.nameID)
  same('NameID Format', expect.name_id_format, profile.nameIDFormat)
  return `NameID=${profile.nameID}`
}

type Check = {
  name: string
  basis: string
  expectation: Expectation
  run: () => Promise<string>
  known?: KnownViolation
}

const checks: Check[] = []
for (const response of expect.responses) {
  const samlResponse = readFileSync(join(out, response.file), 'utf8').trim()
  const process_ = (options?: Partial<SPOptions>) =>
    processResponse(samlResponse, response.signed_response, response.authn_request_id, options)
  checks.push(
    {
      name: `Response（${response.label}）: SP が受理し、要求に対応する NameID を得る`,
      basis: 'saml-profiles-2.0-os 4.1.4.2、4.1.4.3、4.1.4.5',
      expectation: { want: 'accept' },
      run: () => process_(),
    },
    {
      name: `Response（${response.label}）: NameID を書き換えると署名の検証で拒否する`,
      basis: 'xmldsig-core 3.2.1、saml-profiles-2.0-os 4.1.4.5',
      expectation: { want: 'reject', reason: /Invalid (document )?signature/ },
      run: () =>
        processResponse(
          tamperNameID(samlResponse),
          response.signed_response,
          response.authn_request_id,
        ),
    },
    {
      name: `Response（${response.label}）: Audience にない SP は拒否する`,
      basis: 'saml-core-2.0-os 2.5.1.4',
      expectation: { want: 'reject', reason: /audience mismatch/ },
      run: () => process_({ audience: 'https://other-sp.example.com' }),
    },
    {
      name: `Response（${response.label}）: 別の IdP を信頼する SP は拒否する`,
      basis: 'saml-profiles-2.0-os 4.1.4.2',
      expectation: { want: 'reject', reason: /Unknown SAML issuer/ },
      run: () => process_({ idpIssuer: 'https://other-idp.example' }),
    },
    {
      name: `Response（${response.label}）: SP が送っていない要求への応答は拒否する`,
      basis: 'saml-profiles-2.0-os 4.1.4.3、saml-core-2.0-os 3.2.2',
      expectation: { want: 'reject', reason: /InResponseTo is not valid/ },
      run: () => process_({ pendingRequestIDs: [] }),
    },
  )
}

const logoutQuery = readFileSync(join(out, expect.logout_response_query), 'utf8').trim()

// node-saml は LogoutResponse の Issuer と InResponseTo を SP の設定と照合し、profile を返さない。
// 照合を見ていることは、設定を変えた拒否の項目で確かめる。
async function processLogoutResponse(options: Partial<SPOptions> = {}): Promise<string> {
  const sp = await serviceProvider({
    signedResponse: true,
    pendingRequestIDs: [expect.logout_request_id],
    ...options,
  })
  const { loggedOut, relayState } = await sp.validateRedirectAsync(logoutQuery)
  same('loggedOut', true, loggedOut)
  same('RelayState', expect.relay_state, relayState)
  return 'signed in the query string'
}

checks.push(
  {
    name: 'LogoutResponse（HTTP-Redirect）: SP が署名を検証して受理し、要求に対応する応答と読む',
    basis: 'saml-bindings-2.0-os 3.4.4.1、saml-profiles-2.0-os 4.4.4.2、saml-core-2.0-os 3.7.2',
    expectation: { want: 'accept' },
    run: () => processLogoutResponse(),
  },
  {
    name: 'LogoutResponse（HTTP-Redirect）: 別の IdP を信頼する SP は拒否する',
    basis: 'saml-profiles-2.0-os 4.4.4.2',
    expectation: { want: 'reject', reason: /Unknown SAML issuer/ },
    run: () => processLogoutResponse({ idpIssuer: 'https://other-idp.example' }),
  },
  {
    name: 'LogoutResponse（HTTP-Redirect）: SP が送っていない要求への応答は拒否する',
    basis: 'saml-core-2.0-os 3.2.2',
    expectation: { want: 'reject', reason: /InResponseTo is not valid/ },
    run: () => processLogoutResponse({ pendingRequestIDs: [] }),
  },
)

const verdicts: Verdict[] = []
for (const check of checks) {
  const observation = await observe(check.run)
  const verdict = judge(check.expectation, observation, check.known)
  verdicts.push(verdict)
  const want =
    check.expectation.want === 'accept' ? 'accept' : `reject /${check.expectation.reason.source}/`
  console.log(`${verdict.toUpperCase().padEnd(15)} ${check.name}`)
  console.log(`    want=${want} got=${observation.got} (${check.basis})`)
  console.log(`    ${observation.detail}`)
  if (verdict === 'known-violation')
    console.log(`    known violation, fixed by ${check.known?.workItem}`)
}
const count = (v: Verdict) => verdicts.filter((x) => x === v).length
console.log(
  `\nnode-saml ${nodeSamlPackage.version} on Bun ${Bun.version}: ${verdicts.length} checks, ` +
    `${count('mismatch')} mismatched, ${count('known-violation')} known violations, ` +
    `${count('harness-error')} harness errors`,
)
process.exit(exitCode(verdicts))
