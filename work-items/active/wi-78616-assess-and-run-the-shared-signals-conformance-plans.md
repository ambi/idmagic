---
status: pending
authors: [tn]
risk: low
reversibility: reversible
created_at: 2026-11-29
priority: p3
group: development-process
depends_on: []
change_kind: tooling
spec_impact: { kind: none, reason: "OpenID Foundation の SSF の試験計画を IdMagic に当てられるかを調べ、当てられる計画を mise run test-conformance に足す。規範と製品のコードは変えない。" }
---

# Shared Signals Framework の適合試験を当てられるかを確かめ、当てられる計画を足す

## 動機

IdMagic は SET の送信と受信を提供する（`docs/modules/sharedsignals/standards.md`）。
スイートには `openid-ssf-transmitter-test-plan`、`openid-ssf-receiver-test-plan` と、その CAEP の計画がある。
ただし IdMagic は SSF の Discovery と Stream Management API を提供せず、ストリームは管理者が管理 API で登録する（SSF10-SUB-ID の宣言）。
送信側の計画は Discovery とストリームの管理を前提にする見込みなので、そのままでは当たらない可能性がある。

## 対象範囲

- 各計画が前提にする機能（Discovery、Stream Management API、配送方式、検証用のイベント）をスイートのコードで確かめ、IdMagic が当てられる計画と変種を決める。
- 当てられる計画を `infra/conformance/plans.txt` に足して実行し、失敗を分類して一覧と起票に反映する。
- 当てられない計画は、足りない機能を起票するかを判断して記録する。

## 対象外

- SSF の Discovery と Stream Management API の実装。要るとわかったら別に起票する。

## タスク

- [ ] T001 [Research] 各計画の前提と、IdMagic の対応を比べる。
- [ ] T002 [Run] 当てられる計画を足して実行し、失敗を分類する。
- [ ] T003 [Docs] 結論と計画の前提を `docs/development/conformance-suite.md` に書く。

## 検証

- 当てられる計画が最後まで実行され、一覧の外に失敗がない。当てられない計画は理由が記録されている。

## リスク

当てられない計画を無理に足すと、IdMagic の違反ではない失敗が一覧に積もる。前提を確かめてから足す。
