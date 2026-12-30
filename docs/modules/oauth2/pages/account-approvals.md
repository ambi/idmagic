# 本人宛ての承認依頼

Agent の実行や認可の依頼を確認して承認または拒否する。

- URL：`/account/approvals`（ID：`account-approvals`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [同意と承認](../../../reference/ui-pages/account/consent/README.md)
- 入口：本人のポータル
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 要求元、対象、要求内容と期限
- 承認と拒否
- 判断の完了通知

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| decide | 承認・拒否 | 再認証と判断の記録成功 | OAuth2.DecideMyApprovalRequest | 対象を一覧から除き、判断を通知する | このページ |
| failure | 判断 | 再認証の中止、期限切れまたは API の拒否 | なし | 判断を確定せず理由を表示する | このページ（error） |
