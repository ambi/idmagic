# Agent の資格情報

この文書は、Agent の資格情報の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[IdManagement](../README.md) / [ページ一覧](README.md) / Agent の資格情報

分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)

`admin-agent-credentials`　`/admin/agents/$agentId/credentials`

認証に使う資格情報を作成または関連付ける

| 項目 | 内容 |
| --- | --- |
| 主担当 | [IdManagement](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | Agent 詳細 |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | 紐付け済みの資格情報の認証方式、公開鍵のサムプリントか JWKS の URL、主体と発行元、最終のトークン発行、既存の資格情報と、新規の公開鍵を使う・SPIFFE ID を使うの選択、公開鍵の貼り付け、ブラウザーでの生成と秘密鍵のダウンロード、JWKS の URL からの取得の選択、SPIFFE ID と、そのトラストドメインを検証するワークロード ID 発行元の表示または登録への案内、ワークロード ID 発行元との関連付けの追加・編集と一致の試行、OIDC の関連付けは鍵による認証に加える条件であることの説明、WAG の外部主体との対応付けの一覧、追加、有効性の変更と削除、作成後の関連付けの部分失敗、解除の確認と関連するリソースサーバー |

利用手順は[IdManagement のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| bind | ready | 作成または関連付け | 常時 | IdMagic.OAuth2.Operations.CreateAdminOAuth2Client、IdMagic.IdManagement.Operations.BindAgentCredential | 資格情報を登録し Agent へ関連付けて再取得する | [Agent の資格情報](admin-agent-credentials.md) / ready | 対象の識別子と操作の入力値 |
| workloadCredential | ready | SPIFFE ID で作成 | 常時 | IdMagic.WorkloadIdentity.Operations.ListWorkloadTrustBundles、IdMagic.OAuth2.Operations.CreateAdminOAuth2Client、IdMagic.IdManagement.Operations.BindAgentCredential、IdMagic.WorkloadIdentity.Operations.CreateAgentWorkloadBinding | クライアント、束縛と関連付けを順に作り、失敗した段階から再試行できるようにする | [Agent の資格情報](admin-agent-credentials.md) / ready | 対象の識別子と操作の入力値 |
| unbind | ready | 解除を確認 | 常時 | IdMagic.IdManagement.Operations.UnbindAgentCredential | 関連付けを解除して資格情報を再取得する | [Agent の資格情報](admin-agent-credentials.md) / ready | 対象の識別子と操作の入力値 |
| trustBundles | ready | ワークロード ID 発行元を管理 | 常時 | UI 内の操作 | 移動先を表示する | [ワークロード ID 発行元](../../workloadidentity/pages/admin-workload-identity.md) / ready | なし |
| registerProvider | ready | ワークロード ID 発行元を追加 | 常時 | UI 内の操作 | 移動先を表示する | [ワークロード ID 発行元の登録](../../workloadidentity/pages/admin-workload-trust-bundle-create.md) / ready | なし |
| workloadBindings | ready | ワークロードの関連付けを試行、追加、編集、有効化、無効化または削除 | 常時 | IdMagic.WorkloadIdentity.Operations.PreviewAgentWorkloadBindings、IdMagic.WorkloadIdentity.Operations.CreateAgentWorkloadBinding、IdMagic.WorkloadIdentity.Operations.UpdateAgentWorkloadBinding、IdMagic.WorkloadIdentity.Operations.EnableAgentWorkloadBinding、IdMagic.WorkloadIdentity.Operations.DisableAgentWorkloadBinding、IdMagic.WorkloadIdentity.Operations.DeleteAgentWorkloadBinding | 一致を表示し、保存した関連付けを再取得する | [Agent の資格情報](admin-agent-credentials.md) / ready | 対象の識別子と操作の入力値 |
| wagAgentLinks | ready | WAG の対応付けを追加、有効化、無効化または削除 | 常時 | IdMagic.WorkloadIdentity.Operations.ListWagProviders、IdMagic.WorkloadIdentity.Operations.ListWagAgentLinks、IdMagic.WorkloadIdentity.Operations.CreateWagAgentLink、IdMagic.WorkloadIdentity.Operations.UpdateWagAgentLink、IdMagic.WorkloadIdentity.Operations.DeleteWagAgentLink | 保存した対応付けを再取得する | [Agent の資格情報](admin-agent-credentials.md) / ready | 対象の識別子と操作の入力値 |
| resourceServer | ready | リソースサーバーを登録 | 常時 | UI 内の操作 | 移動先を表示する | [MCP サーバーの登録](../../oauth2/pages/admin-mcp-resource-server-create.md) / ready | なし |
| back | ready | 戻る | 常時 | UI 内の操作 | 移動先を表示する | [Agent 詳細](admin-agent-detail.md) / ready | なし |

## 表示状態

| 状態 | 表示 |
| --- | --- |
| ready | 取得した内容を表示する。 |
| loading | ページ移動中は直前の表示を保つ。初回の取得はルーターが扱う。 |
| error | 表示できなければ共通エラーを表示し、操作失敗は操作の近くに残す。 |
| forbidden | 権限不足を表示し、未反映の状態を保つ。 |
| expired | 認証が必要なページでは再認可し、復帰できなければログインへ移る。 |
| success | 成功した操作を一度通知し、表示内容を再取得する。 |
| invalid | 入力不備の表示は共通フォーム規則に従う。項目ごとの規則は別に定義する。 |
| submitting | 実行中の操作を示し、二重送信を防ぐ。 |

## 関連する設計

- [TypeSpec の定義](../../../../spec/idmagic/modules/identity-management/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[IdManagementのページ一覧へ戻る](README.md)
