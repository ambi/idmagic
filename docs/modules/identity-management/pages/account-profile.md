# 本人のプロフィール

本人の基本情報と公開された属性を確認する。

- URL：`/account/profile`（ID：`account-profile`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [プロフィール](../../../reference/ui-pages/account/profile/README.md)
- 入口：本人のポータル、編集完了
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- ユーザー名、表示名、氏名、メール
- 属性グループごとの登録内容
- 編集の入口と更新通知

## 操作

| 操作 | 契機 | 条件 | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| edit | プロフィールを編集 | リンクを選択したとき | 編集可能な項目を表示する | [本人のプロフィールの編集](account-profile-edit.md) |
| email | メールアドレスを変更 | リンクを選択したとき | 確認の依頼へ進む | [本人のメールアドレス](account-emails.md) |
