# WAG 発行元の詳細

信頼登録を参照し、外部の主体を Agent に対応付ける。

- URL：`/admin/workload-identity/wag-providers/$providerId`（ID：`admin-wag-provider-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ワークロード ID 発行元](../../../reference/ui-pages/admin/workload/README.md)
- 入口：ワークロード ID 発行元
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/workloadidentity/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 発行元、鍵取得元と識別クレームの参照専用表示
- 編集と確認付きの有効性変更
- エージェントへの対応付けの一覧、個別か条件での追加、有効性の変更と削除
- 発行元のすべての個体を対象にする条件と、個別の対応付けの削除の警告
- 対応先がなく拒否した外部主体と、その主体からの対応付けの開始

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| edit | 編集 | なし | 移動先を表示する | [WAG 発行元の編集](admin-wag-provider-edit.md) |
| status | 有効性の変更を確認 | WorkloadIdentity.UpdateWagProvider、WorkloadIdentity.GetWagProvider | 発行元を更新し再取得する | このページ |
| agentLinks | 対応付けを追加、有効化、無効化または削除 | WorkloadIdentity.ListWagAgentLinks、WorkloadIdentity.CreateWagAgentLink、WorkloadIdentity.UpdateWagAgentLink、WorkloadIdentity.DeleteWagAgentLink | 保存した対応付けを再取得する | このページ |
| back | 戻る | なし | 移動先を表示する | [ワークロード ID 発行元](admin-workload-identity.md) |
