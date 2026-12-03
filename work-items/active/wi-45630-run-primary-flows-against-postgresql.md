---
status: pending
authors: [tn]
risk: low
reversibility: reversible
created_at: 2026-12-03
priority: p3
group: development-process
depends_on: []
change_kind: tooling
spec_impact: { kind: none, reason: "既存の利用経路の検査を、定期 CI で PostgreSQL でも実行する。製品の振る舞いは変えない。" }
---

# 定期 CI で主要な利用経路を PostgreSQL でも検査する

## 動機

2026-12-03 に [wi-75482](../done/wi-75482-restore-refresh-token-tenant-on-postgres.md) で直した欠陥では、PostgreSQL の構成で `refresh_token` のグラントが約 5 か月、常に拒否されていた。
この種のアダプターの欠陥の主な防御は、永続化の共有契約に呼び出し側が頼る約束を検査させる [wi-38815](../done/wi-38815-verify-caller-promises-in-persistence-contracts.md) が担う。

共有契約では捕まえられない故障が残る。

- PostgreSQL の構成で、どのアダプターを結ぶか、必須の依存を渡すかといった組み立ての誤り。2026-12-03 に適合試験のスタックを PostgreSQL へ移したとき、メモリの構成では worker が配線されていなかった（[wi-34884](../done/wi-34884-run-back-channel-logout-in-conformance-stack.md)）。
- ポートの約束に書かれていない、ユースケースが暗黙に頼る前提。
- 複数のモジュールにまたがる作用の組み合わせ。

一方、利用経路を通す上位の検査はほぼメモリで動く。

- `backend/shared/http/server_http` のテストは 100 ファイルのうち 3 ファイルだけが PostgreSQL を使う。
- HTTP 統合テストの組み立て `backend/shared/http/testing_stack` は PostgreSQL の構成を持たない。
- UI の E2E（`frontend/tests/e2e/fixtures.ts`）は `PERSISTENCE: memory` に固定している。

## 対象範囲

- `testing_stack` が PostgreSQL のアダプターで組み立てられるようにする。
- 主要ユースケースの経路を中心に、上位のテストを PostgreSQL の構成でも実行するジョブを、毎日の定期 CI（`.github/workflows/idmagic-scheduled.yaml`）に足す。
- この安全網の役割と、普段の CI に置かない理由を、テスト方針に書く。

## 対象外

- 永続化の共有契約の強化は [wi-38815](../done/wi-38815-verify-caller-promises-in-persistence-contracts.md) で扱う。アダプターの属性や約束の欠落はそちらで、取り込みの前に捕まえる。
- 普段の CI での PostgreSQL の経路の実行。wi-38815 が主な防御を担うので、この項目の結果で検出が翌日では遅い故障が見つかった場合に見直す。
- メモリの実装の廃止や、全テストの PostgreSQL への移行。

## 設計

普段の CI に置かず定期 CI に置くのは、次の理由による。

- 上位のテストを広く DB で流すと、`server_http` だけで数倍の時間になり得る（2026-12-03 の時点でメモリで 862 件、約 3 分）。
- DB はテストの間で状態を共有するので、テストごとのテナントの分離が全体に要り、状態の漏れによる不安定さが増える。
- この安全網が捕まえる組み立ての誤りは、主に構成を変えたときに起きる。翌日の検出でも、原因を構成の変更に絞り込める。

既存の定期 CI は、重く、日常の変更でほとんど結果が変わらない検査を置く場所であり、この基準に合う。
埋め込みの PostgreSQL（`idmagic-dev-infra`）と、Go の DB テストの準備（`backend/shared/storage/testing_postgres`）は既にある。
上位のテストを丸ごと流す案と、主要ユースケースの経路だけを流す案は、実行時間とテストの間の分離の費用を測って着手時に決める。

## 計画

`testing_stack` の PostgreSQL の構成を作り、組み立ての誤りを一時的に入れて経路の検査が失敗することを確かめてから、定期 CI に載せる。

## タスク

- [ ] T001 [Design] PostgreSQL で流すテストの範囲と、テストの間の分離の方式を決める。
- [ ] T002 [Stack] `testing_stack` を PostgreSQL で組み立てる。
- [ ] T003 [Verify] PostgreSQL の構成での組み立ての誤りを、経路の検査が検出することを確かめる。
- [ ] T004 [CI] 定期 CI のジョブを足し、テスト方針に役割を書く。

## 検証

- 定期 CI のジョブを `workflow_dispatch` で手動実行し、選んだテストが PostgreSQL の構成で通ることを確かめる。
- T003 で、組み立ての誤りを一時的に入れてジョブが失敗することを確かめる。

## リスク

定期 CI の失敗は取り込みの後に届くので、放置されると安全網として働かない。
失敗の通知の経路は既存の定期 CI と同じであり、失敗を作業項目に起票する運用をテスト方針に書く。
