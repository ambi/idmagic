# OAuth2 のデータ

この文書は、OAuth2 の Aggregate を扱う。

## 集約

| Aggregate | 境界の内側にあるもの | 他の Aggregate との関係 |
| --- | --- | --- |
| `OAuth2Client` | クライアントのメタデータ、認証方式、クライアントシークレットの資格情報、`ClaimMappingPolicy` | `Tenant` を `tenant_id` で参照する。`Application` から参照される |
| `Consent` | `(subject, client_id)` ごとの付与済みのスコープの集合 | `OAuth2Client` と User を参照する |
| `AuthorizationRequest`、`AuthorizationCodeRecord`、`PARRecord` | 認可の要求、認可コード、プッシュした要求 | `OAuth2Client` を参照する |
| `DeviceAuthorization` | デバイスコードとユーザーコード | `OAuth2Client` を参照する |
| `RefreshTokenRecord` | リフレッシュトークンとそのファミリー | `OAuth2Client` と User を参照する |
| `ApprovalRequest` | 人間の承認の判断と CIBA のポーリングの記録 | `OAuth2Client` と User を参照する |
| `McpResourceServer` | MCP のリソースサーバー。マネージド型の公開 URL、上流設定、Gateway の規則も資源登録が所有し、資格情報は保持しない。`authorization_details` の型は組み込みの 2 種類だけで、保存しない | `Tenant` を `tenant_id` で参照する |
| `AgentGuardrailPolicy` | Agent の発行の上限とテナントのデフォルト | `Tenant` を `tenant_id` で、`Agent` を `agent_id` で参照し、Agent の削除で消える |
| `CrossAppAccessIssuePolicy`、`CrossAppAccessRedeemPolicy` | ID-JAG の発行と受け入れの許可 | `Tenant` を `tenant_id` で参照する。クライアントは `client_id` で、接続は Authentication の `IdentityProviderConnection` を `provider_id` で参照する |

`ClaimMappingPolicy` は `OAuth2Client` の内側の値であり、独立した Aggregate ではない。

## テーブルの説明

### `mcp_tool_catalogs`

MCP のリソースサーバーから受け取った最新のツールカタログ（REQ-OAUTH2-086）。
公開の候補にだけ使い、登録の更新時刻と独立して置き換える。

- `fingerprint`：内容の比較に使う指紋。空文字はカラムを追加する前の行を表し、比べずに置き換える。
- `previous_tools`、`previous_complete`：内容が変わる直前の一覧。
- `changed_at`：最新の内容を初めて受信した時刻。
- `previous_tools`、`previous_complete`、`changed_at` の三つは、揃って `NULL` か非 `NULL` になる。

### `agent_guardrail_policies`

Agent のガードレール（REQ-OAUTH2-077）。

- `scope_key`：Agent の `id`。テナントのデフォルトは空文字である。
