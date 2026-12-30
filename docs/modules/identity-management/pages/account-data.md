# 本人のデータ

本人のデータを JSON として取得する。

- URL：`/account/data`（ID：`account-data`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [プロフィール](../../../reference/ui-pages/account/profile/README.md)
- 入口：本人のポータル
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 取得するデータの説明
- ダウンロードの入口
- 取得失敗の表示

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| download | データをダウンロード | 取得成功 | IdManagement.ExportAccountData | ブラウザーへ本人のデータを渡す | ダウンロード（external） |
