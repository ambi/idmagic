# Agent の資格情報

認証に使う資格情報を作成または関連付ける。

- URL：`/admin/agents/$agentId/credentials`（ID：`admin-agent-credentials`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：Agent 詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 紐付け済みの資格情報の認証方式、公開鍵のサムプリントか JWKS の URL、主体と発行元、最終のトークン発行
- 既存の資格情報と、新規の公開鍵を使う・SPIFFE ID を使うの選択
- 公開鍵の貼り付け、ブラウザーでの生成と秘密鍵のダウンロード、JWKS の URL からの取得の選択
- SPIFFE ID と、そのトラストドメインを検証するワークロード ID 発行元の表示または登録への案内
- ワークロード ID 発行元との関連付けの追加・編集と一致の試行、OIDC の関連付けは鍵による認証に加える条件であることの説明
- WAG の外部主体との対応付けの一覧、追加、有効性の変更と削除
- 作成後の関連付けの部分失敗
- 解除の確認と関連するリソースサーバー

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| bind | 作成または関連付け | OAuth2.CreateAdminOAuth2Client、IdManagement.BindAgentCredential | 資格情報を登録し Agent へ関連付けて再取得する | このページ |
| workloadCredential | SPIFFE ID で作成 | WorkloadIdentity.ListWorkloadTrustBundles、OAuth2.CreateAdminOAuth2Client、IdManagement.BindAgentCredential、WorkloadIdentity.CreateAgentWorkloadBinding | クライアント、束縛と関連付けを順に作り、失敗した段階から再試行できるようにする | このページ |
| unbind | 解除を確認 | IdManagement.UnbindAgentCredential | 関連付けを解除して資格情報を再取得する | このページ |
| trustBundles | ワークロード ID 発行元を管理 | なし | 移動先を表示する | [ワークロード ID 発行元](../../workloadidentity/pages/admin-workload-identity.md) |
| registerProvider | ワークロード ID 発行元を追加 | なし | 移動先を表示する | [ワークロード ID 発行元の登録](../../workloadidentity/pages/admin-workload-trust-bundle-create.md) |
| workloadBindings | ワークロードの関連付けを試行、追加、編集、有効化、無効化または削除 | WorkloadIdentity.PreviewAgentWorkloadBindings、WorkloadIdentity.CreateAgentWorkloadBinding、WorkloadIdentity.UpdateAgentWorkloadBinding、WorkloadIdentity.EnableAgentWorkloadBinding、WorkloadIdentity.DisableAgentWorkloadBinding、WorkloadIdentity.DeleteAgentWorkloadBinding | 一致を表示し、保存した関連付けを再取得する | このページ |
| wagAgentLinks | WAG の対応付けを追加、有効化、無効化または削除 | WorkloadIdentity.ListWagProviders、WorkloadIdentity.ListWagAgentLinks、WorkloadIdentity.CreateWagAgentLink、WorkloadIdentity.UpdateWagAgentLink、WorkloadIdentity.DeleteWagAgentLink | 保存した対応付けを再取得する | このページ |
| resourceServer | リソースサーバーを登録 | なし | 移動先を表示する | [MCP サーバーの登録](../../oauth2/pages/admin-mcp-resource-server-create.md) |
| back | 戻る | なし | 移動先を表示する | [Agent 詳細](admin-agent-detail.md) |
