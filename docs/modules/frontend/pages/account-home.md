# アカウントの概要

本人の登録状態と各セルフサービスの入口を示す。

- URL：`/account`（ID：`account-home`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [入口と共通表示](../../../reference/ui-pages/account/navigation/README.md)
- 入口：サービスの入口、ポータルのホーム
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/frontend/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 必須アクション、MFA、メールの状態
- プロフィール、セキュリティ、アプリケーション、アクティビティの入口

## 操作

| 操作 | 契機 | 条件 | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| profile | プロフィール | リンクを選択したとき | 登録情報を表示する | [本人のプロフィール](../../identity-management/pages/account-profile.md) |
| security | セキュリティ | リンクを選択したとき | 認証手段と通知を表示する | [本人のセキュリティ設定](../../authentication/pages/account-security.md) |
