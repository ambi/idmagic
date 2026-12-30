# Agent の登録

責任者と認証の方法を指定する。

- URL：`/admin/agents/new`（ID：`admin-agent-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：Agent 一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 基本情報と、責任者のユーザーまたはグループ
- ユーザーがサインインして使う、ワークロード ID、公開鍵、後で設定するの選択と、選んだ方法の直下の入力
- クライアント ID メタデータ文書の URL と、Claude Code、Codex、VS Code の URL を入れるボタン、ユーザーの代理でだけ動くことの説明
- トークンの発行に人の承認を求めるかのオンとオフ
- 登録済みのワークロード ID 発行元の選択または登録への案内と、発行元の形式に合わせた主体の入力、GitHub のリポジトリの ID の取得
- 公開鍵の貼り付け、ブラウザーでの生成、JWKS の URL からの取得の選択
- 段階ごとの進捗と失敗した段階からの再試行
- 登録後の、エージェントを動かす環境に設定する値と、トークンを得る設定の例、MCP サーバーを割り当てる画面への導線

## 操作

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- | --- |
| assign | success | MCP サーバーを割り当てる | 常時 | なし | 移動先を表示する | [Agent への MCP サーバーの割り当て](admin-agent-resources.md) |
| save | ready | 登録 | 常時 | WorkloadIdentity.ListWorkloadTrustBundles、IdManagement.RegisterAgent、OAuth2.CreateAdminOAuth2Client、IdManagement.BindAgentCredential、WorkloadIdentity.CreateAgentWorkloadBinding | Agent、資格情報と関連付けを順に登録し、結果、設定の例と MCP サーバーを割り当てる導線を表示する | このページ（success） |
| githubRepository | ready | GitHub から ID を取得 | 常時 | WorkloadIdentity.FindGitHubRepository | 所有者とリポジトリの ID を入れるか、手で入力する欄と手順を示す | このページ |
| retry | ready | 失敗した登録を再試行 | 途中の段階が失敗 | なし | 作成済みの対象を保ち、残りの設定を再試行する | このページ |
| detail | success | 作成した Agent を開く | 常時 | なし | 移動先を表示する | [Agent 詳細](admin-agent-detail.md) |
| registerProvider | ready | ワークロード ID 発行元を追加 | 常時 | なし | 移動先を表示する | [ワークロード ID 発行元の登録](../../workloadidentity/pages/admin-workload-trust-bundle-create.md) |
| cancel | ready | キャンセルまたは戻る | 常時 | なし | 移動先を表示する | [Agent 一覧](admin-agents.md) |
