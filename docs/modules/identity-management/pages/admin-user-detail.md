# ユーザー詳細

現在のプロフィール、権限、所属と認証の状態を確認する。

- URL：`/admin/users/$id`（ID：`admin-user-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ユーザー管理](../../../reference/ui-pages/admin/users/README.md)
- 入口：管理コンソールのユーザー一覧または対象ユーザーの詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- プロフィール
- ロールと出どころ（直接の割り当て、付与するグループ）
- 所属グループと所属の種類
- 認証情報とセッションの一覧
- 必須アクション
- 利用者のリスクの水準、理由と、解除の確認
- 連携先ごとの停止の反映状況（待機、実行中、成功、失敗、記録なし、確認できない）とタスクの詳細への入口
- 無効化の確認では、IdMagic の中で止まるものと連携先で行うことを分けて示す
- 無効化、削除の予約、完全削除と復元の確認。削除はユーザー名の入力で確認する
- MFA 登録の一時免除の発行と取消
- 解除する認証情報を選ぶリセットのダイアログ

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| edit | 編集 | 常時 | なし | 移動先を表示する | [ユーザーの編集](admin-user-edit.md) | ユーザー ID |
| group | 所属グループを開く | 常時 | なし | 移動先を表示する | [グループ一覧](admin-groups.md) | グループ ID |
| status | 無効化を確認または有効化 | 常時 | IdManagement.DisableAdminUser、IdManagement.EnableAdminUser | 状態を変更して詳細を再取得する | このページ | 対象の識別子と操作の入力値 |
| delete | 削除を確認または復元 | 確認が成立し API が受理 | IdManagement.DeleteAdminUser、IdManagement.RestoreAdminUser | 削除の予約または復元を反映して詳細を再取得する | このページ | ユーザー ID |
| purge | 完全削除を確認 | 削除予約中で、確認が成立し API が受理 | IdManagement.DeleteAdminUser | 一覧へ移る | [ユーザー一覧](admin-users.md) | ユーザー ID |
| bypass | MFA 登録の免除を発行または取消 | 常時 | Authentication.IssueMfaEnrollmentBypass、Authentication.RevokeMfaEnrollmentBypass | 免除の状態を更新する | このページ | 対象の識別子と操作の入力値 |
| resetAuthenticators | 認証情報のリセットを確認 | 常時 | Authentication.ResetUserAuthenticators | 選んだ認証情報を解除し結果を表示する | このページ | 対象の識別子と操作の入力値 |
| provisioning | 連携先の状況を再取得 | 常時 | Provisioning.GetUserProvisioning | 連携先ごとの停止の反映状況を更新する | このページ | 対象の識別子と操作の入力値 |
| task | 連携先のタスクを開く | 常時 | なし | 移動先を表示する | [アプリケーションのプロビジョニング](../../provisioning/pages/admin-application-provisioning.md) | アプリケーション ID、タスク ID |
| clearRisk | 利用者のリスクの解除を確認 | 常時 | Authentication.ClearUserRisk | リスクなしの表示に変える | このページ | 対象の識別子と操作の入力値 |
| back | 一覧へ戻る | 常時 | なし | 移動先を表示する | [ユーザー一覧](admin-users.md) | なし |
| stepUp | 管理操作 | API が再認証を要求 | なし | 再認証後に元の操作を一度だけ再試行する | 再認証（dialog） | 元の操作と再認証の要求 |
