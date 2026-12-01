---
status: pending
authors: [tn]
risk: medium
created_at: 2026-12-02
priority: p1
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/oauth2/features/client.md, requirement: REQ-OAUTH2-016 }
  - { path: docs/modules/oauth2/standards.md, requirement: RFC7591-REDIRECT-URI }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.RegisterClient }
---

# フラグメントを含むリダイレクト URI の登録を拒否する

## 動機

OpenID Foundation の `oidcc-redirect-uri-regfrag` では、動的登録の `redirect_uris` にフラグメントを含む URI を渡すと、IdMagic が 201 を返した。
クライアントの検証は URL として解釈できることを調べるが、フラグメントの有無は調べない。
このため、認可のコールバック先として仕様が認めない値を登録できる。

## 対象範囲

- 動的登録でフラグメントを含む URI を拒否し、クライアントと使用量の記録を残さない。
- 同じリダイレクト URI を保存する管理操作と既存データの扱いを着手時に確認する。
- URI のクエリを保持し、登録値の照合規則を保つ。

## 対象外

- ログアウトのリダイレクト URI と、クライアントが登録できる URI スキームの見直し。

## 設計

2026-12-02 に [RFC 6749 §3.1.2](https://www.rfc-editor.org/rfc/rfc6749.html#section-3.1.2) と [OIDC Dynamic Client Registration §2、§3.3](https://openid.net/specs/openid-connect-registration-1_0.html#ClientMetadata) の本文を確認した。
RFC 6749 はリダイレクト URI のクエリを許可し、フラグメントを禁じる。
動的登録と管理操作が共通の検証を使えるか、登録済みの値を読む経路を確認して決める。

## 計画

拒否する入口と既存クライアントの扱いを決め、仕様と実装を更新した後に適合試験で確かめる。

## タスク

- [ ] T001 リダイレクト URI を保存する入口と、既存の登録値の扱いを決める。
- [ ] T002 規範とテストを更新し、動的登録で不正な値を拒否する。
- [ ] T003 試験が合格したら、適合試験の期待失敗を外す。

## 検証

- `mise run test-conformance -- --rerun 4` の `oidcc-redirect-uri-regfrag` が 400 と登録エラーを受け取る。
- フラグメントのない正当な URI は登録できる。
- 拒否された登録の後にクライアントも使用量の増分も残らない。

## リスク

判定を広げ過ぎると、仕様が許すクエリやパーセント符号化を含む URI まで拒否する。
正常例と拒否例を公開入口で確かめる。
