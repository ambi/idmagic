---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-11
priority: p3
group: development-process
depends_on: [wi-99632-separate-reusable-practices-from-idmagic-specifics]
change_kind: tooling
spec_impact:
  kind: none
  reason: "開発の作業単位と、それを前提にする開発用の検査とツールだけを変え、外部から観測できる振る舞い、TypeSpec の契約、規範要素は変えない。"
---

# IdMagic の作業単位を GitHub の issue と Pull Request へ移す

## 動機

[wi-99632](../done/wi-99632-separate-reusable-practices-from-idmagic-specifics.md) で、仕様先行の開発方法の汎用部分を、issue と Pull Request を単位とする skills として ambi/skills へ切り出した。
IdMagic は作業項目（`work-items/`）を使い続けているので、同じ方法論の記述が二つあり、IdMagic は ambi/skills の skills を使えない。

2026-12-11 の時点で、active の作業項目は 169 件、done は 1022 件ある。
`tools/check`（`check-work-items`、仕様影響の照合、作業項目のグループと依存）、`tools/work-item`（完了の移動と縮約）、`tools/work-item-number`、`tools/brief`、`tools/verification` の CI 計画、`tools/changed-packages` が `work-items/` を読む。

優先度は `development-process` の基準 p2 から下げて p3 とする。
現在は一人の開発であり、作業項目の制約（push 前に見えない、担当を持てない）が実害になっていないためである。
ambi/skills を IdMagic で採用すると決めたら、優先度を上げてすぐに着手する。
着手までは IdMagic の文書と ambi/skills に同じ方針が並び、片方の変更はもう片方へ自動では伝わらないので、その期間を延ばさない。

## 対象範囲

- 作業単位を issue に、完了の記録を Pull Request の説明（マージコミットの本文）にする。
- active の作業項目を、機械的に全件を写さず、仕分けしてから issue へ移す。
  - 不要になったもの、ほかに含まれるものは、移さずに理由を残して終える。
  - p2 は issue にし、p3 は本文を数行に縮めて `draft` を付けた issue にする。
  - 本文は作業項目の写しではなく、エージェントが書き直した十数行の要約（今の結論）にし、元の全文は最後のコミットの permalink で示す。
- 起票時の重複探しのために、全 issue をローカルへ書き出す `mise` タスクを作り、ambi/skills の差し込み点「issue の写し」に指定する。
- 作業項目の仕組みを残さず、作業項目に依存する検査とツール（`check-work-items`、`move-work-item`、`work-item-number`、`brief` の作業項目の読み取り、仕様影響の検査の作業項目の照合）を撤去する。依存とグループは GitHub の sub-issue と依存関係（blocked by）に任せる。
- GitHub に届かないときや手元で書き始めるときは、ambi/skills の issue の下書き（`.issues/drafts/`、`.gitignore` に入れてコミットしない）を使う。作業項目と issue の二つを正式な記録として並べると、検査、完了の手順、重複探しが二重になるためである。
- `AGENTS.md` の `## 開発プロセスの設定` から「issue で起票した作業だけに適用する」という試行の限定を外し、作業項目の手順と参照先の表を ambi/skills の skills へ置き換える。
- 次の文書と repo skills を、ambi/skills との差分（IdMagic の値、担保手段、適用状況）だけに縮める。
  - `docs/development/specification-first-workflow.md`、`docs/formats/work-item-format.md`
  - `docs/design/application/design-guidelines.md`、`docs/development/coding-style.md`
  - `docs/development/testing.md`、`docs/design/application/api-guidelines.md`
- repo skills の `spec-change` と `update-design` は ambi/skills の同名の skill と名前が重なるので、移行と同時に repo 側を消すか、IdMagic 固有の差分だけを持つ別名へ替える。

## 対象外

- done の作業項目の移行。履歴として `work-items/done/` に残す。

## 未解決の問い

- 主要ユースケースの証拠の完了時検査を、Pull Request の説明から行うか、やめてレビューに任せるか。仕様影響の検査は、試行の ambi/idmagic#2 で、作業項目の外のコミットに宣言を求めず、特性化テストの書き換えにだけ理由のトレーラーを求める形にした。
- `brief` が作業項目の `kind` と対象から読む節を選ぶ仕組みを、issue のラベルから行えるか。
- CI と開発環境から GitHub API を使う前提を置けるか。

## 検証

- `mise run check-work-items`、`mise run check-links`、`mise run verify`。
- 移行後の一つの変更を、issue の起票から Pull Request の取り込みまで ambi/skills の skills で通す。

## リスク

- 仕様影響と証拠の機械検査を失うと、宣言の漏れをレビューだけで見つけることになる。
  検査の代わりを決めてから作業項目の検査を外す。
