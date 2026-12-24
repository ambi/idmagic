# OAuth2 のデータ

この文書は、OAuth2 の Aggregate を扱う。

## 集約

| Aggregate | 境界の内側にあるもの | 他の Aggregate との関係 |
| --- | --- | --- |
| `OAuth2Client` | クライアントのメタデータ、認証方式、クライアントシークレットの資格情報、`ClaimMappingPolicy`、段階のクレームを公開する接続先の ID | `Tenant` を `tenant_id` で参照する。`Application` から参照される |
| `Consent` | `(subject, client_id)` ごとの付与済みのスコープの集合 | `OAuth2Client` と User を参照する |
| `AuthorizationRequest`、`AuthorizationCodeRecord`、`PARRecord` | 認可の要求、認可コード、プッシュした要求 | `OAuth2Client` を参照する |
| `DeviceAuthorization` | デバイスコードとユーザーコード | `OAuth2Client` を参照する |
| `RefreshTokenRecord` | リフレッシュトークンとそのファミリー | `OAuth2Client` と User を参照する |
| `ApprovalRequest` | 人間の承認の判断と CIBA のポーリングの記録 | `OAuth2Client` と User を参照する |
| `McpResourceServer` | MCP のリソースサーバー。トークンの宛先、スコープ、操作の規則を持つ | `Tenant` を `tenant_id` で参照する |
| `McpGateway` | Gateway の配置方法、Gateway のクライアント、上流と集約の登録を持つ | `Tenant`、`OAuth2Client`、上流と集約の `McpResourceServer` を参照する |
| `AgentGuardrailPolicy` | Agent の発行の上限とテナントのデフォルト | `Tenant` を `tenant_id` で、`Agent` を `agent_id` で参照し、Agent の削除で消える |
| `CrossAppAccessIssuePolicy`、`CrossAppAccessRedeemPolicy` | ID-JAG の発行と受け入れの許可 | `Tenant` を `tenant_id` で参照する。クライアントは `client_id` で、接続は Authentication の `IdentityProviderConnection` を `provider_id` で参照する |

`ClaimMappingPolicy` は `OAuth2Client` の内側の値であり、独立した Aggregate ではない。

## テーブルの説明



### `agent_guardrail_policies`

Agent のガードレール（REQ-OAUTH2-077）。

- `scope_key`：Agent の `id`。テナントのデフォルトは空文字である。
