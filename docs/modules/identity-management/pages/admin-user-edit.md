# ユーザーの編集

プロフィール、ロールとカスタム属性を一回の保存で変更する。

- URL：`/admin/users/$id/edit`（ID：`admin-user-edit`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ユーザー管理](../../../reference/ui-pages/admin/users/README.md)
- 入口：管理コンソールのユーザー一覧または対象ユーザーの詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- プロフィールの編集
- 定義済みのロールの選択と説明、ロールの定義へのリンク、変更内容の確認
- admin を新しく加える保存の前の確認
- グループから得たロールと付与するグループへのリンク
- 属性定義に応じたカスタム属性
- 所属グループの追加と除外。保存を待たず即時に反映する
- 必須アクションの設定と解除
- セッションの個別失効とすべての失効

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| groups | グループへ追加または除外 | 常時 | IdManagement.AddGroupMember、IdManagement.RemoveGroupMember | 所属グループを再取得する | このページ | 対象の識別子と操作の入力値 |
| group | 所属グループを開く | 常時 | なし | 移動先を表示する | [グループ一覧](admin-groups.md) | グループ ID |
| requiredAction | 必須アクションを切り替える | 常時 | IdManagement.SetUserRequiredAction、IdManagement.ClearUserRequiredAction | ユーザーを再取得して切り替えを通知する | このページ | 対象の識別子と操作の入力値 |
| sessions | セッションを失効またはすべて失効を確認 | 常時 | Authentication.RevokeSession、Authentication.RevokeUserSessions | セッション一覧を更新する | このページ | 対象の識別子と操作の入力値 |
| save | 保存 | 変更内容を確認し保存に成功 | IdManagement.UpdateAdminUser | 更新後の詳細を再取得して一度通知する | [ユーザー詳細](admin-user-detail.md) | ユーザー ID |
| cancel | キャンセル | 常時 | なし | 未保存の入力を破棄して詳細へ戻る | [ユーザー詳細](admin-user-detail.md) | ユーザー ID |
| roles | ロールの定義を開く | 常時 | なし | 移動先を表示する | [ロール一覧](admin-roles.md) | なし |
| failure | 保存 | 更新の拒否または競合 | なし | 入力を保持し問題を操作の近くに残す | このページ（error） | 対象の識別子と操作の入力値 |
