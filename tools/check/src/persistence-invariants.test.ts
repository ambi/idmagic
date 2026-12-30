import { describe, expect, it } from 'bun:test'
import { reportBypasses } from './check-persistence-invariants.ts'
import { invariantBypasses } from './persistence-invariants.ts'

const MODULE = 'example.com/app'
const DOMAIN = {
  path: 'user/domain/user.go',
  source: `package domain
type User struct { ID string }
type Note struct { ID string }
func (u *User) Validate() error { return nil }
`,
}

function bypasses(body: string, extra: { path: string; source: string }[] = []) {
  const source = `package db_postgres
import (
	"context"
	userdomain "example.com/app/user/domain"
)
${body}`
  return invariantBypasses(
    [DOMAIN, ...extra, { path: 'user/internal/db_postgres/users.go', source }],
    MODULE,
  ).map(({ function: name, type, kind }) => `${kind} ${name} ${type}`)
}

describe('invariantBypasses: 書き込み', () => {
  it('検証しない保存を見つける', () => {
    expect(
      bypasses(`func (r *Repo) Save(ctx context.Context, u *userdomain.User) error {
	return New(r.Pool).Upsert(ctx, UpsertParams{ID: u.ID})
}`),
    ).toEqual(['write Save User'])
  })

  it('自分か、値を渡す先の補助関数が検証する保存を認める', () => {
    expect(
      bypasses(`func (r *Repo) Save(ctx context.Context, u *userdomain.User) error {
	if err := u.Validate(); err != nil { return err }
	return nil
}
func (r *Repo) Create(ctx context.Context, u *userdomain.User) error { return write(ctx, u) }
func write(ctx context.Context, u *userdomain.User) error {
	if err := u.Validate(); err != nil { return err }
	return New(r.Pool).Upsert(ctx, UpsertParams{ID: u.ID})
}`),
    ).toEqual([])
  })

  it('別の引数だけを検証する保存を見つける', () => {
    expect(
      bypasses(`func (r *Repo) Swap(ctx context.Context, before, after *userdomain.User) error {
	return before.Validate()
}`),
    ).toEqual(['write Swap User'])
  })

  it('まとめて受け取った要素を一つずつ検証する保存を認める', () => {
    const loop = (statement: string) =>
      bypasses(`func (r *Repo) SaveAll(ctx context.Context, users []*userdomain.User) error {
	for _, u := range users {
		${statement}
	}
	return nil
}`)
    expect(loop('if err := u.Validate(); err != nil { return err }')).toEqual([])
    expect(loop('_ = u.ID')).toEqual(['write SaveAll User'])
  })

  it('変更を関数で受け取る更新が、結果を検証しないことを見つける', () => {
    const update = (statement: string) =>
      bypasses(`func (r *Repo) Update(ctx context.Context, change func(*userdomain.User) (*userdomain.User, error)) error {
	u, err := change(nil)
	${statement}
	return New(r.Pool).Upsert(ctx, UpsertParams{ID: u.ID})
}`)
    expect(update('')).toEqual(['write Update User'])
    expect(update('if err := u.Validate(); err != nil { return err }')).toEqual([])
  })

  it('検証を書いたコメントと文字列を、検証とみなさない', () => {
    expect(
      bypasses(`func (r *Repo) Save(ctx context.Context, u *userdomain.User) error {
	// u.Validate() は呼び出し側が行う
	log("u.Validate()")
	return nil
}`),
    ).toEqual(['write Save User'])
  })
})

describe('invariantBypasses: 復元', () => {
  it('検証しない組み立てを見つけ、検証する組み立てを認める', () => {
    const restore = (result: string) =>
      bypasses(`func fromRow(row *Row) (*userdomain.User, error) {
	u := &userdomain.User{ID: row.ID}
	return u, ${result}
}`)
    expect(restore('nil')).toEqual(['restore fromRow User'])
    expect(restore('u.Validate()')).toEqual([])
  })

  it('組み立てた値を渡す先が検証すれば認める', () => {
    const restore = (result: string) =>
      bypasses(`func fromRow(row *Row) (*userdomain.User, error) {
	u := &userdomain.User{ID: row.ID}
	return u, fill(u, row)
}
func fill(u *userdomain.User, row *Row) error { return ${result} }`)
    expect(restore('nil')).toEqual(['restore fromRow User'])
    expect(restore('u.Validate()')).toEqual([])
  })

  it('JSON から読む変数の宣言も組み立てとして扱う', () => {
    expect(
      bypasses(`func decode(payload []byte) (*userdomain.User, error) {
	var u userdomain.User
	return &u, json.Unmarshal(payload, &u)
}`),
    ).toEqual(['restore decode User'])
  })

  it('不変条件のない型と、エラーに添える空の値は対象にしない', () => {
    expect(
      bypasses(`func note(row *Row) (userdomain.Note, error) { return userdomain.Note{ID: row.ID}, nil }
func fail() (userdomain.User, error) { return userdomain.User{}, errFailed }`),
    ).toEqual([])
  })
})

it('別のパッケージから再公開した型を、元の型と同じに扱う', () => {
  const alias = {
    path: 'account/domain/account.go',
    source: `package domain
import userdomain "example.com/app/user/domain"
type Account = userdomain.User
`,
  }
  const adapter = {
    path: 'account/internal/db_postgres/accounts.go',
    source: `package db_postgres
import accountdomain "example.com/app/account/domain"
func (r *Repo) Save(a *accountdomain.Account) error { return nil }
`,
  }
  expect(bypasses('', [alias, adapter])).toEqual(['write Save User'])
})

it('埋め込んだ型から得た Validate も、外側の型の不変条件として扱う', () => {
  const embedded = {
    path: 'policy/domain/policy.go',
    source: `package domain
type Limits struct { Max int }
func (l Limits) Validate() error { return nil }
type Policy struct {
	ID string
	Limits
}
`,
  }
  const adapter = (statement: string) => ({
    path: 'policy/internal/db_postgres/policies.go',
    source: `package db_postgres
import policydomain "example.com/app/policy/domain"
func (r *Repo) Save(p *policydomain.Policy) error { ${statement} }
`,
  })
  expect(bypasses('', [embedded, adapter('return nil')])).toEqual(['write Save Limits'])
  expect(bypasses('', [embedded, adapter('return p.Validate()')])).toEqual([])
})

it('別の値の検証が、検証しない補助関数の呼び出しを隠さない', () => {
  expect(
    bypasses(`func (r *Repo) Commit(ctx context.Context, m Mutation) error {
	if err := m.Rule.Validate(); err != nil { return err }
	return write(ctx, m.User)
}
func write(ctx context.Context, u *userdomain.User) error {
	return New(r.Pool).Upsert(ctx, UpsertParams{ID: u.ID})
}`),
  ).toEqual(['write Commit User'])
})

it('例外に当たる違反を除き、不要になった例外を報告する', () => {
  const bypass = { path: 'a.go', function: 'Lock', type: 'Request', kind: 'write' as const }
  const exceptions = new Map([['a.go Lock Request', 'names a lock']])
  expect(reportBypasses([bypass], exceptions)).toEqual([])
  expect(reportBypasses([], exceptions)).toEqual([
    'fail  remove the stale persistence-invariants exception: a.go Lock Request',
  ])
})
