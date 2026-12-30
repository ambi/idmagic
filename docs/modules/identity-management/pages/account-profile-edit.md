# 本人のプロフィールの編集

本人に編集が許可された基本情報と属性を更新する。

- URL：`/account/profile/edit`（ID：`account-profile-edit`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [プロフィール](../../../reference/ui-pages/account/profile/README.md)
- 入口：本人のプロフィール
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 基本情報の入力
- editable_attributes の定義に応じた入力
- 保存とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 保存 | 更新成功 | IdManagement.UpdateUserProfile | プロフィールへ戻り success 通知を表示する | [本人のプロフィール](account-profile.md) |
| cancel | キャンセル・戻る | リンクを選択したとき | なし | 変更を送信せずプロフィールへ戻る | [本人のプロフィール](account-profile.md) |
| failure | 保存 | 更新拒否または通信失敗 | なし | 入力を保持して問題を表示する | このページ（error） |
