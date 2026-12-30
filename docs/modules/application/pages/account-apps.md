# 本人のアプリケーションランチャー

利用可能なアプリケーションを起動し表示順を変更する。

- URL：`/account/apps`（ID：`account-apps`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [アプリケーション](../../../reference/ui-pages/account/applications/README.md)
- 入口：本人のポータル
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/application/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- カテゴリ別のアプリケーションカード
- 起動の入口
- ドラッグ操作またはキーボードによる並べ替え
- 保存中と保存失敗

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| reorder | 表示順を変更 | 並べ替えが確定 | Application.ReorderMyApplications | 並べ替えた順序を保存する | このページ |
| launch | アプリケーションを選択 | launch_url がありドラッグ操作の直後でない | なし | 別タブでアプリケーションを開く | 呼び出し元アプリケーション（external） |
