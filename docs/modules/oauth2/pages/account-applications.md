# 本人の同意と Agent への委任

アプリケーションへの同意を取り消し、Agent の委任を管理する。

- URL：`/account/applications`（ID：`account-applications`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [同意と承認](../../../reference/ui-pages/account/consent/README.md)
- 入口：本人のポータル
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 同意したアプリケーションとスコープ
- Agent ごとの委任・期限・利用履歴
- 委任の追加

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| revokeConsent | 同意を取り消す | 取り消し成功 | OAuth2.RevokeMyConsent | アプリケーションを同意一覧から除く | このページ |
| grant | Agent に委任 | 付与成功 | OAuth2.GrantMyAgentDelegation | 委任を一覧へ反映し入力を消す | このページ |
| revokeDelegation | 委任を取り消す | 取り消し成功 | OAuth2.RevokeMyAgentDelegation | 委任を一覧から除く | このページ |
| failure | 更新 | API の拒否または通信失敗 | なし | 問題を表示して未確定の操作を残す | このページ（error） |
