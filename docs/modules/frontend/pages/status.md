# 認証と承認の結果

操作が終わったことと次の入口を案内する。

- URL：`/status`（ID：`status`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [入口と共通表示](../../../reference/ui-pages/authentication/navigation/README.md)
- 入口：承認・拒否・ログアウトの結果
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/frontend/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- approved、denied、signed-out、authentication-required に応じた説明
- ログアウト後のアカウントと管理コンソールへの入口

## 操作

| 操作 | 契機 | 条件 | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| account | アカウントへログイン | signed-out | 本人のポータルの認可を開始する | [アカウントの概要](account-home.md) |
| admin | 管理コンソールへログイン | signed-out | 管理コンソールの認可を開始する | [管理ダッシュボード](admin-dashboard.md) |
