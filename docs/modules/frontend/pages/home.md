# サービスの入口

アカウントと管理コンソールの入口を示す。

- URL：`/`（ID：`home`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [入口と共通表示](../../../reference/ui-pages/authentication/navigation/README.md)
- 入口：直接アクセス
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/frontend/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 各ポータルへのリンク
- デモ有効時のデモログイン案内

## 操作

| 操作 | 契機 | 条件 | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| account | アカウントを開く | リンクを選択したとき | 本人のポータルへ進む | [アカウントの概要](account-home.md) |
| admin | 管理コンソールを開く | リンクを選択したとき | テナントのダッシュボードへ進む | [管理ダッシュボード](admin-dashboard.md) |
