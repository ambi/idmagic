# 管理ダッシュボード

テナントの概要と管理操作への入口を示す。

- URL：`/admin`（ID：`admin-dashboard`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [入口と共通表示](../../../reference/ui-pages/admin/navigation/README.md)
- 入口：サービスの入口、管理コンソールのホーム
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/frontend/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- ユーザー、アプリケーション、同意の集計とセキュリティスコア
- 推奨するセキュリティ設定への入口
- クォータの使用量
- 管理メニュー

## 操作

| 操作 | 契機 | 条件 | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| users | 管理メニューのユーザー | リンクを選択したとき | ユーザー管理へ進む | [ユーザー一覧](../../identity-management/pages/admin-users.md) |
| signInPolicy | サインインポリシーを設定 | リンクを選択したとき | MFA を求める規則を設定する | [サインインポリシー](../../application/pages/admin-sign-in-policy.md) |
| federation | フェデレーションを設定 | リンクを選択したとき | Microsoft Entra ID のアプリを作成する | [アプリケーションの追加](../../application/pages/admin-application-create.md) |
