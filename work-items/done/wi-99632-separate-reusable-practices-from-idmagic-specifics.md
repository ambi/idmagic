---
status: completed
---

# 仕様先行の開発方法の汎用部分を、issue と Pull Request を単位とする skills として別リポジトリへ切り出す

仕様先行の開発方法の汎用部分を、IdMagic の中の部分木ではなく別リポジトリ ambi/skills へ、GitHub の issue を単位とする skills として切り出した（ambi/skills の 58e8cef から 67d68f9 まで）。
`spec-first-workflow`、`design-guidelines`、`new-issue`、`resolve-issue`、`spec-change`、`update-design` の六つで、リポジトリごとに異なりうる値は差し込み点の名前で参照する。
基準ブランチ（`main`）、マージ方式（merge commit）、ブランチ名（Conventional Branch）、ラベル、Project（使わない）、公開状態（利用者がいるものとして扱う）にはデフォルトを置き、利用するリポジトリは `AGENTS.md` の `## 開発プロセスの設定` にデフォルトと違う値と、検査のコマンドや仕様と設計文書の置き場所だけを書く。
設計方針、コーディングスタイル、テスト方針、既存コードの変更、HTTP API の規則も、言語、タスクランナー、製品に依存しない部分を移し、規則の担保手段と適用状況、API の区分のような製品の値は利用するリポジトリの設計文書に残す形にした。
作業項目の形式はチームでは記録が見えず、担当と採番を持てないため、汎用側では issue を作業単位、Pull Request の説明を完了の記録にし、GitHub Project のかんばんは使うときだけ設定する。
issue の状態は `draft`、`waiting`、`ready` のラベル（Project を使うなら Status）で表し、人手が要る作業には `manual` を付ける。
作業が終わっても効き続ける判断は、ADR や `decisions.md` のような判断記録に置く。
issue はソフトウェアの変更に限らず運用、インフラ、設計、企画、資料を含むので、`resolve-issue` は共通の手順と成果物の種類ごとの進め方に分け、種類は作業項目の `change_kind` に `infrastructure` と `research` を加えた `kind:` のラベルで表す。
issue の規模は待ち時間を除いて長くても数日とし、大きすぎれば sub-issue へ分割し、小さすぎれば意味的に含む issue へ吸収する。
IdMagic の仕様、契約、文書は変えず、ambi/skills を試すために、issue で起票した作業だけに適用する `## 開発プロセスの設定` を `AGENTS.md` に置き、GitHub のラベルを `kind:`、`priority:`、`risk:` と状態のラベルに揃えてデフォルトのラベルを消した。
取り込みは、意図して分けたコミットと Pull Request の説明の両方を履歴に残すため、merge commit で試す。
IdMagic 自身の移行は wi-58223 に残した。
