# サインインポリシー

テナントのデフォルトの規則とアプリごとの上書きを確認する。

- URL：`/admin/sign-in-policy`（ID：`admin-sign-in-policy`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [セキュリティ](../../../reference/ui-pages/admin/security/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/application/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- デフォルトの規則の閲覧とページ内での編集
- 条件と要求する認証の強さ
- アプリケーション別の規則と編集への入口

## 操作

| 操作 | 契機 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- |
| save | 編集して保存 | Application.UpdateTenantDefaultSignInPolicy | デフォルトのサインイン規則を更新し閲覧へ戻す | このページ | 対象の識別子と操作の入力値 |
| cancel | キャンセル | なし | 編集を破棄して現在の規則を表示する | このページ | 対象の識別子と操作の入力値 |
| application | アプリの規則を編集 | なし | 移動先を表示する | [アプリケーションの編集](admin-application-edit.md) | アプリケーション ID |
