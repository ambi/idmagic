---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-06
priority: p2
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/identity-management/features/data-export.md, requirement: REQ-IDMANAGEMENT-079 }
  - { path: docs/modules/identity-management/features/data-export.md, requirement: REQ-IDMANAGEMENT-039 }
  - { path: docs/modules/identity-management/features/dynamic-group.md, requirement: REQ-IDMANAGEMENT-069 }
  - { path: docs/modules/identity-management/features/dynamic-group.md, requirement: REQ-IDMANAGEMENT-070 }
---

# IdManagement の状態遷移表と実装の食い違いを、表、要件、実装のどれかを直して解消する

## 動機

wi-86874 のモデルベースのテストは、DataExportLifecycle と DynamicMembershipEvaluationLifecycle の状態遷移表から予測した結果と実装の結果を比べ、次の食い違いを見つけた。
テストは、食い違いを既知の項目として記録し、項目が残っている限り現在の実装の挙動を確かめる（2026-12-06 時点）。

| 状態機械 | セル | 表の予測 | 実装の挙動 | 関係する規範 |
| --- | --- | --- | --- | --- |
| DataExportLifecycle | succeeded × 保持期限の経過 | `DataExportExpired` を発行して expired へ遷移する | 参照の時刻で expired と導くだけで、経過を記録する処理もイベントもない | REQ-IDMANAGEMENT-079 は参照の時点の導出として書く。TypeSpec の `DataExportExpired` は「ファイルそのものを消去した」と説明する |
| DataExportLifecycle | running × 生成の終了（生成が失敗し、試行が上限に達していない） | queued へ戻す | エクスポートは一試行（`MaxAttempts: 1`）で投入するので、このセルに到達しない | REQ-IDMANAGEMENT-039 |
| DynamicMembershipEvaluationLifecycle | queued × 実行の開始 | `DynamicMembershipEvaluationStarted` を発行する | 発行しない。Go のドメインイベントの型もない | TypeSpec が型を宣言し、どの要件も発行の条件を述べない |
| DynamicMembershipEvaluationLifecycle | running × 全件の再評価の終了（失敗し、試行が上限に達した） | `DynamicMembershipEvaluationFailed` を発行する | 発行しない。Go のドメインイベントの型もない | TypeSpec が型を宣言し、どの要件も発行の条件を述べない |
| DynamicMembershipEvaluationLifecycle | running × 全件の再評価の終了（規則がない、無効である、版が異なる） | 遷移の表の行が `DynamicMembershipEvaluated` を付ける | 発行しない | REQ-IDMANAGEMENT-069 は「イベントを発行せずに成功として終わる」と定め、実装と一致する。表の遷移の行だけが食い違う |

`check-event-contract` は Go のドメインイベントの型を対象にするので、TypeSpec にだけある三つのイベントは負債台帳に現れない。

## 対象範囲

- 表の各行を、[仕様にない振る舞いの分類](../../docs/development/specification-first-workflow.md#仕様にない振る舞いの分類)の「状態遷移表から予測するモデルベースのテストの失敗」に従って、(a) 表と要件を実装に合わせるか、(c) 実装を表に合わせるかに分類し、設計に記録する。
- 分類に従って、一次情報の JSON（`backend/idmanagement/testdata/*.statemachine.json`）、機能仕様、TypeSpec、実装を直す。
- 解消した食い違いを、モデルベースのテストの既知の項目（`dataExportUnreachable`、`dataExportUnemitted`、`dynamicEvaluationUnemitted`）から消す。

## 対象外

- IdManagement 以外のモジュールの状態機械。[wi-51017](wi-51017-model-test-the-remaining-state-machines-from-their-matrices.md) が扱う。
- `JobRetried` の発行。Jobs の worker が発行し、JobLifecycle の表で wi-51017 が扱う。

## 設計

分類の候補は次のとおりで、選択は着手時に決める。

- 古い版の再評価のジョブ：REQ-IDMANAGEMENT-069 が発行しないと定めるので、表の側の誤りである見込みが高い。遷移の表を、評価を終えた場合と古いジョブの場合で分けるか、Effects に条件を書く。
- 保持期限の経過：(a) 遷移の表から `DataExportExpired` を外し、TypeSpec の宣言を消す。(c) 期限後に成果物を消去する処理を作り、`DataExportExpired` を発行する。成果物の消去は保存量と個人情報の保持期間に関わるので、(c) を選ぶならデータの保持の設計（`docs/design/data/lifecycle.md`）と合わせる。
- 再評価の開始と最終の失敗：(a) 遷移の表のイベントを `JobStarted` と `JobFailed` に置き換え、TypeSpec の宣言を消す。(c) 二つのイベントを Go に足して発行する。監査で再評価の失敗を規則の版と結び付けて読む必要があるかで決める。
- エクスポートの再試行のセル：(a) 表のセルを消し、一試行であることを要件に書く。

## タスク

- [ ] T001 [Spec] 食い違いごとに分類を決め、設計に記録する。
- [ ] T002 [Spec] 分類に従って一次情報の表、機能仕様、TypeSpec を直す。
- [ ] T003 [App] (c) と分類した食い違いの実装を直す。
- [ ] T004 [Test] モデルベースのテストの既知の項目を消し、テストを通す。

## 検証

- `mise run check-spec`：表の一次情報と生成した表の一致。
- `mise run test-go-package -- ./backend/idmanagement/internal/handlers_http`：モデルベースのテスト。

## リスク

- イベントを足す、または消すと、監査ログを読む側の期待が変わる。
  TypeSpec の宣言を消す場合は、宣言を参照する生成物と文書が残らないことを確かめる。
