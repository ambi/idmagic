# 認証コールバック

ポータルの認証応答を処理し、処理できない応答の結果を表示する。

- URL：`/callback`（ID：`callback`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [入口と共通表示](../../../reference/ui-pages/authentication/navigation/README.md)
- 入口：OIDC の認可応答
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/frontend/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 認可コードの交換中は遷移を継続する
- デモの成功、拒否、MFA 要件不足の表示
- ポータルと再試行の入口

## 操作

| 操作 | 契機 | 条件 | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| resume | コールバックの処理 | 要求の state と交換が成立 | 保持したポータルの戻り先へ進む | [アカウントの概要](account-home.md) |
| account | アカウントへ | リンクを選択したとき | アカウントの認可を開始する | [アカウントの概要](account-home.md) |
