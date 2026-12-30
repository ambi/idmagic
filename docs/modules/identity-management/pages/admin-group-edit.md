# グループの編集

属性、ロール、所属と動的ルールを管理する。

- URL：`/admin/groups/$groupId/edit`（ID：`admin-group-edit`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [グループ管理](../../../reference/ui-pages/admin/groups/README.md)
- 入口：一覧または詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 基本情報、属性と定義済みのロールの保存。admin を新しく加える保存の前の確認
- SCIM 管理元の注意
- メンバーの追加と除外。エージェントの Group では Agent の追加と除外
- メンバーの CSV 取り込みと出力の入口
- 動的ルールのビルダーと CEL 編集、プレビュー、有効化
- ロール委任の申請と取消

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| save | 保存 | 変更があり保存が成功 | IdManagement.UpdateGroup | 詳細へ戻る | [グループ詳細](admin-group-detail.md) | なし |
| rule | ルールを保存・試行・有効化または無効化 | 常時 | IdManagement.UpdateDynamicGroupRule、IdManagement.PreviewDynamicGroupRule、IdManagement.EnableDynamicGroupRule、IdManagement.DisableDynamicGroupRule | ルールまたは試行結果を表示する | このページ | 対象の識別子と操作の入力値 |
| delegation | 委任を申請または取消 | 常時 | IdManagement.SetGroupRoleDelegation | 委任の状態を更新する | このページ | 対象の識別子と操作の入力値 |
| members | メンバーを追加または除外 | 常時 | IdManagement.AddGroupMember、IdManagement.RemoveGroupMember、IdManagement.AddGroupAgentMember、IdManagement.RemoveGroupAgentMember | メンバーを再取得する | このページ | 対象の識別子と操作の入力値 |
| importMembers | メンバーを取り込む | 静的なメンバーで外部の管理元がない | なし | 移動先を表示する | [グループメンバーの CSV インポート](admin-group-member-import.md) | なし |
| exportMembers | メンバーを出力する | 常時 | なし | 移動先を表示する | [グループメンバーの CSV エクスポート](admin-group-members-export.md) | なし |
| member | メンバーのユーザーを開く | 常時 | なし | 移動先を表示する | [ユーザー一覧](admin-users.md) | ユーザー名 |
| cancel | キャンセルまたは戻る | 常時 | なし | 移動先を表示する | [グループ詳細](admin-group-detail.md) | なし |
| roles | ロールの定義を開く | 常時 | なし | 移動先を表示する | [ロール一覧](admin-roles.md) | なし |
