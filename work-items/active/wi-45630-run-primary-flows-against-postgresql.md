---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-03
priority: p2
group: development-process
depends_on: []
change_kind: tooling
spec_impact: { kind: none, reason: "既存の利用経路の検査を PostgreSQL でも実行する。製品の振る舞いは変えない。" }
---

# 主要な利用経路を PostgreSQL でも検査する

## 動機

2026-12-03 に [wi-75482](../done/wi-75482-restore-refresh-token-tenant-on-postgres.md) で直した欠陥では、PostgreSQL の構成で `refresh_token` のグラントが約 5 か月、常に拒否されていた。
本番は PostgreSQL を使うが、利用経路を通す上位の検査はほぼメモリで動いている。

- `backend/shared/http/server_http` のテストは 100 ファイルのうち 3 ファイルだけが PostgreSQL を使う。
- HTTP 統合テストの組み立て `backend/shared/http/testing_stack` は PostgreSQL の構成を持たない。
- UI の E2E（`frontend/tests/e2e/fixtures.ts`）は `PERSISTENCE: memory` に固定している。
- 適合試験のスタックは [wi-34884](wi-34884-run-back-channel-logout-in-conformance-stack.md) で PostgreSQL へ移したが、CI のゲートには入っていない。

メモリのアダプターは構造体をそのまま返すので、保存と読み出しの対応付けの誤りが起きない。
メモリだけで流す検査は、PostgreSQL のアダプターの欠陥を利用経路の失敗として観測できない。

## 対象範囲

- `testing_stack` が PostgreSQL のアダプターで組み立てられるようにする。
- 主要ユースケースの経路（認可コードの交換、リフレッシュ、ログアウト、動的登録など）を選び、CI で PostgreSQL でも実行する。
- 選んだ経路と、メモリだけで流す経路の基準を、テスト方針に書く。

## 対象外

- 永続化の共有契約の強化は [wi-38815](wi-38815-compare-whole-values-in-persistence-contracts.md) で扱う。アダプターの項目の欠落はそちらで捕まえ、この項目は配線と経路の欠陥を捕まえる。
- メモリの実装の廃止や、全テストの PostgreSQL への移行。この項目の結果を見てから判断する。

## 設計

全テストを PostgreSQL で流すと、実行時間とデータの分離の費用が大きい。
主要な経路だけを両方の構成で流す案と、UI の E2E を PostgreSQL へ寄せる案を比べ、着手時に決める。
埋め込みの PostgreSQL（`idmagic-dev-infra`）と、Go の DB テストの準備（`backend/shared/storage/testing_postgres`）は既にある。
比べる観点は、検出できる故障、CI の実行時間、テストの間の状態の分離である。

## 計画

`testing_stack` の PostgreSQL の構成を作り、リフレッシュの経路で wi-75482 の欠陥の再現を検出できることを確かめてから、経路を広げる。

## タスク

- [ ] T001 [Design] 両方の構成で流す経路と、実行の方式を決める。
- [ ] T002 [Stack] `testing_stack` を PostgreSQL で組み立てる。
- [ ] T003 [Verify] リフレッシュの経路で、テナントを落とすアダプターを検出することを確かめる。
- [ ] T004 [CI] 選んだ経路を CI で PostgreSQL でも実行し、テスト方針に基準を書く。

## 検証

- `mise run test-go` で、選んだ経路が両方の構成で通ることを確かめる。
- T003 で、テナントを落とす変更を一時的に入れて経路の検査が失敗することを確かめる。

## リスク

DB を使う経路が増えると CI が遅くなり、テストの間の状態が漏れやすくなる。
経路の数と実行時間を計画で測り、テナントごとに状態を分ける。
