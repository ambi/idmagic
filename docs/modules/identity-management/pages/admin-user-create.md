# ユーザーの追加

初期資格情報とプロフィールを指定してユーザーを作成する。

- URL：`/admin/users/new`（ID：`admin-user-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ユーザー管理](../../../reference/ui-pages/admin/users/README.md)
- 入口：管理コンソールのユーザー一覧または対象ユーザーの詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- ユーザー名と表示名
- メールと確認済みの指定
- 初期パスワード
- 定義済みのロールから選ぶ初期ロール
- admin を加える作成の前の確認

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| create | 追加 | 作成に成功 | IdManagement.CreateAdminUser | 作成したユーザーの詳細を取得する | [ユーザー詳細](admin-user-detail.md) | 作成したユーザー ID |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [ユーザー一覧](admin-users.md) | なし |
| failure | 追加 | 作成を拒否または通信失敗 | なし | 入力を保持して問題を表示する | このページ（error） | 対象の識別子と操作の入力値 |
