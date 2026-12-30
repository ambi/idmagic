---
name: end-work
description: 済んだ変更をコミットし、基準ブランチへの取り込みと push、または Pull Request の作成まで進めて作業を終える。コミット、マージ、取り込み、push、Pull Request の作成を頼まれたときに使う。
---

# 作業を終える

済んだ変更について、頼まれたところまで進める。issue を作らずに直した変更にも使う。

| 依頼 | 行うこと |
| --- | --- |
| `end-work` | 取り込み方法が Pull Request なら `end-work pr`、直接取り込みなら `end-work push` と同じ |
| `end-work commit` | [コミット](references/commit.md) |
| `end-work merge` | 必要ならコミットし、手元の基準ブランチへ[直接取り込む](references/merge-without-pr.md)。検査と作業ブランチの片付けも行い、push はしない |
| `end-work push` | `end-work merge` に加えて基準ブランチを push し、対象のリモート issue を[完了の記録](../work-on-issue/references/issue-records.md#完了の記録)に従って閉じる |
| `end-work pr` | 必要ならコミットし、[Pull Request を作成](references/open-pull-request.md)する。マージはしない |

言葉で頼まれた場合も、この表の当たる行を選ぶ。push と Pull Request の作成は、`end-work`、`end-work push`、`end-work pr` か、利用者の明示の依頼があるときだけ行う。

基準ブランチは `origin` のデフォルトブランチ、取り込み方法のデフォルトは Pull Request とする。

## 進め方

1. 現在のブランチと作業ツリー、対象の変更、取り込み先を確かめる。push まで行うなら、push 先もコミット前に確かめる。基準ブランチとの差分が依頼の範囲に収まることを確かめる。対象の変更やブランチを特定できなければ、利用者に確かめる。
2. push か Pull Request の作成まで行うなら、対象の issue の完了チェックリストを確かめる。取り込みや push を済ませないと満たせない項目を除いて未完了の項目があれば、進めずに利用者へ伝える。
3. すでに済んだ操作があれば、その先から始める。すでに通った検査があれば、検査名と対象のコミットを次の手順へ引き継ぐ。直接取り込みで複数のブランチが指定されていれば、一度にまとめて行う。
4. 途中で止まったときは、対象ブランチ、完了した操作、残った操作を明らかにする。再開時は、行う操作に応じて現在のコミット、取り込み結果、リモートの先端、既存の Pull Request を確かめ、残った操作から続ける。
5. 作ったコミット、取り込んだ先、push 先、消したブランチ、閉じた issue、Pull Request の URL のうち、実行した操作の結果を示す。
