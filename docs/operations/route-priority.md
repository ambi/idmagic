# 経路の優先度リファレンス

この文書は、組み立て済みのルーターと、流入制御のミドルウェアが適用する優先度の分類から
`mise run generate-route-reference` が生成する。手で編集しない。
この文書と分類が食い違うと `mise run check-route-reference` が失敗する。

API プロセスが飽和すると、優先度の低いクラスから順にリクエストを拒否し、503、`Retry-After`、
`urn:idmagic:error:service_overloaded` の Problem Details を返す。
拒否は経路の振り分けの後、どのハンドラーよりも前に起きるので、拒否したリクエストは状態を変えない。
閾値、デフォルト値、運用上の理由は `docs/modules/system/decisions.md` にあり、
それらが実装するロードシェディング順序は `docs/design/performance/capacity.md` が規範として定める。

接頭辞なしと `/realms/{tenant_id}/…` の下の両方から到達できる経路は一度だけ載せる。
どちらの形も同じクラスに属する。

## クラス

| クラス | ロードシェディングのステージ | 同時実行数の上限 | 飽和したときの動作 |
| --- | --- | --- | --- |
| `management_bulk` | 3 | `ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS` | 最初に拒否する。集計、エクスポート、インポート、完全な再同期。 |
| `management` | 4 | `ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS` | 一括処理の上限で飽和が解消しなくなったら拒否する。既存のセッションの認証とトークン処理が必要としないすべての経路。 |
| `interactive_auth` | 5 | `ADMISSION_MAX_CONCURRENT_REQUESTS` | 最後に、プロセス全体の上限に達したときだけ拒否する。 |
| `infrastructure` | — | — | 拒否しない。readiness プローブを拒否すると、飽和したすべてのレプリカが一斉に負荷分散から外れる。 |

## 分類規則

パラメーター名を `{}` に揃え、`/realms/{}` の接頭辞を除いたパスへ、表の上から順に適用する。最初に一致した規則を使い、メソッドでは分けない。
接頭辞一致は、そのパス自体か `/` で区切られた配下だけに一致する。どの規則にも一致しない経路は未分類として検査が拒否する。

| 順序 | パス | 一致方式 | クラス |
| --- | --- | --- | --- |
| 1 | `/health` | 完全一致 | `infrastructure` |
| 2 | `/livez` | 完全一致 | `infrastructure` |
| 3 | `/readyz` | 完全一致 | `infrastructure` |
| 4 | `/startupz` | 完全一致 | `infrastructure` |
| 5 | `/metrics` | 完全一致 | `infrastructure` |
| 6 | `/api/admin/v1/audit-events` | 完全一致 | `management_bulk` |
| 7 | `/api/admin/v1/audit-events/export` | 接頭辞 | `management_bulk` |
| 8 | `/api/admin/v1/audit-events/exports` | 接頭辞 | `management_bulk` |
| 9 | `/api/admin/v1/audit-events/search-options` | 接頭辞 | `management_bulk` |
| 10 | `/api/admin/v1/system/audit-events` | 完全一致 | `management_bulk` |
| 11 | `/api/admin/v1/system/audit-events/export` | 接頭辞 | `management_bulk` |
| 12 | `/api/admin/v1/system/audit-events/exports` | 接頭辞 | `management_bulk` |
| 13 | `/api/admin/v1/authentication-event-buckets` | 接頭辞 | `management_bulk` |
| 14 | `/api/admin/v1/users/exports` | 接頭辞 | `management_bulk` |
| 15 | `/api/admin/v1/users/imports` | 接頭辞 | `management_bulk` |
| 16 | `/api/admin/v1/groups/exports` | 接頭辞 | `management_bulk` |
| 17 | `/api/admin/v1/groups/imports` | 接頭辞 | `management_bulk` |
| 18 | `/api/admin/v1/groups/{}/members/exports` | 接頭辞 | `management_bulk` |
| 19 | `/api/admin/v1/groups/{}/members/imports` | 接頭辞 | `management_bulk` |
| 20 | `/api/admin/v1/groups/{}/dynamic-rule/preview` | 接頭辞 | `management_bulk` |
| 21 | `/api/admin/v1/lifecycle-workflows/{}/dry-run` | 接頭辞 | `management_bulk` |
| 22 | `/api/admin/v1/applications/{}/provisioning/full-resync` | 接頭辞 | `management_bulk` |
| 23 | `/api/account/v1/data-export` | 接頭辞 | `management_bulk` |
| 24 | `/authorize` | 接頭辞 | `interactive_auth` |
| 25 | `/token` | 接頭辞 | `interactive_auth` |
| 26 | `/introspect` | 接頭辞 | `interactive_auth` |
| 27 | `/resource-access/approval` | 接頭辞 | `interactive_auth` |
| 28 | `/revoke` | 接頭辞 | `interactive_auth` |
| 29 | `/userinfo` | 接頭辞 | `interactive_auth` |
| 30 | `/par` | 接頭辞 | `interactive_auth` |
| 31 | `/bc-authorize` | 接頭辞 | `interactive_auth` |
| 32 | `/device_authorization` | 接頭辞 | `interactive_auth` |
| 33 | `/end_session` | 接頭辞 | `interactive_auth` |
| 34 | `/session/check` | 接頭辞 | `interactive_auth` |
| 35 | `/.well-known` | 接頭辞 | `interactive_auth` |
| 36 | `/jwks` | 接頭辞 | `interactive_auth` |
| 37 | `/api/auth` | 接頭辞 | `interactive_auth` |
| 38 | `/saml` | 接頭辞 | `interactive_auth` |
| 39 | `/wsfed` | 接頭辞 | `interactive_auth` |
| 40 | `/trust` | 接頭辞 | `interactive_auth` |
| 41 | `/federationmetadata` | 接頭辞 | `interactive_auth` |
| 42 | `/api/branding` | 接頭辞 | `interactive_auth` |
| 43 | `/tenant-branding-assets` | 接頭辞 | `interactive_auth` |
| 44 | `/api/account/v1/step-up` | 接頭辞 | `interactive_auth` |
| 45 | `/register` | 接頭辞 | `management` |
| 46 | `/api/admin/v1` | 接頭辞 | `management` |
| 47 | `/api/upstream-oauth` | 接頭辞 | `management` |
| 48 | `/mcp` | 接頭辞 | `management` |
| 49 | `/api/account/v1` | 接頭辞 | `management` |
| 50 | `/scim/v2` | 接頭辞 | `management` |
| 51 | `/ssf` | 接頭辞 | `management` |
| 52 | `/directory-connector/v1` | 接頭辞 | `management` |
| 53 | `/application-icons` | 接頭辞 | `management` |

## `management_bulk`

経路の数：39

| 経路 | メソッド |
| --- | --- |
| `/api/account/v1/data-export` | GET |
| `/api/admin/v1/applications/{id}/provisioning/full-resync` | POST |
| `/api/admin/v1/audit-events` | GET |
| `/api/admin/v1/audit-events/export` | GET |
| `/api/admin/v1/audit-events/exports` | GET, POST |
| `/api/admin/v1/audit-events/exports/{export_id}` | GET |
| `/api/admin/v1/audit-events/exports/{export_id}/cancel` | POST |
| `/api/admin/v1/audit-events/exports/{export_id}/download` | GET |
| `/api/admin/v1/audit-events/search-options` | GET |
| `/api/admin/v1/authentication-event-buckets` | GET |
| `/api/admin/v1/groups/exports` | GET, POST |
| `/api/admin/v1/groups/exports/{export_id}` | GET |
| `/api/admin/v1/groups/exports/{export_id}/cancel` | POST |
| `/api/admin/v1/groups/exports/{export_id}/file` | GET |
| `/api/admin/v1/groups/imports` | POST |
| `/api/admin/v1/groups/imports/{job_id}` | GET |
| `/api/admin/v1/groups/imports/{preview_job_id}/apply` | POST |
| `/api/admin/v1/groups/{group_id}/dynamic-rule/preview` | POST |
| `/api/admin/v1/groups/{group_id}/members/exports` | GET, POST |
| `/api/admin/v1/groups/{group_id}/members/exports/{export_id}` | GET |
| `/api/admin/v1/groups/{group_id}/members/exports/{export_id}/cancel` | POST |
| `/api/admin/v1/groups/{group_id}/members/exports/{export_id}/file` | GET |
| `/api/admin/v1/groups/{group_id}/members/imports` | POST |
| `/api/admin/v1/groups/{group_id}/members/imports/{job_id}` | GET |
| `/api/admin/v1/groups/{group_id}/members/imports/{preview_job_id}/apply` | POST |
| `/api/admin/v1/lifecycle-workflows/{workflow_id}/dry-run` | POST |
| `/api/admin/v1/system/audit-events` | GET |
| `/api/admin/v1/system/audit-events/export` | GET |
| `/api/admin/v1/system/audit-events/exports` | GET, POST |
| `/api/admin/v1/system/audit-events/exports/{export_id}` | GET |
| `/api/admin/v1/system/audit-events/exports/{export_id}/cancel` | POST |
| `/api/admin/v1/system/audit-events/exports/{export_id}/download` | GET |
| `/api/admin/v1/users/exports` | GET, POST |
| `/api/admin/v1/users/exports/{export_id}` | GET |
| `/api/admin/v1/users/exports/{export_id}/cancel` | POST |
| `/api/admin/v1/users/exports/{export_id}/file` | GET |
| `/api/admin/v1/users/imports` | POST |
| `/api/admin/v1/users/imports/{job_id}` | GET |
| `/api/admin/v1/users/imports/{preview_job_id}/apply` | POST |

## `management`

経路の数：246

| 経路 | メソッド |
| --- | --- |
| `/api/account/v1/access-reviews` | GET |
| `/api/account/v1/access-reviews/{review_id}/items/{item_id}` | POST |
| `/api/account/v1/agent-delegations` | GET, POST |
| `/api/account/v1/agent-delegations/{agent_id}/revoke` | POST |
| `/api/account/v1/api-tokens` | GET, POST |
| `/api/account/v1/api-tokens/{id}` | DELETE |
| `/api/account/v1/applications` | GET |
| `/api/account/v1/applications/order` | GET, PUT |
| `/api/account/v1/approval-requests` | GET |
| `/api/account/v1/approval-requests/{id}/decision` | POST |
| `/api/account/v1/consents` | GET |
| `/api/account/v1/consents/{client_id}/revoke` | POST |
| `/api/account/v1/delegable-agents` | GET |
| `/api/account/v1/email/change-request` | POST |
| `/api/account/v1/email/verify` | POST |
| `/api/account/v1/email/verify-context` | GET |
| `/api/account/v1/linked-identities` | GET |
| `/api/account/v1/linked-identities/{provider_id}` | DELETE, POST |
| `/api/account/v1/mfa/recovery-codes/generate` | POST |
| `/api/account/v1/mfa/recovery-codes/revoke` | POST |
| `/api/account/v1/mfa/totp/enroll/confirm` | POST |
| `/api/account/v1/mfa/totp/enroll/start` | POST |
| `/api/account/v1/mfa/totp/remove` | POST |
| `/api/account/v1/mfa/webauthn/register/finish` | POST |
| `/api/account/v1/mfa/webauthn/register/start` | POST |
| `/api/account/v1/mfa/webauthn/remove` | POST |
| `/api/account/v1/notification-preferences` | GET, PUT |
| `/api/account/v1/profile` | GET, PATCH |
| `/api/account/v1/security` | GET |
| `/api/account/v1/sessions` | GET |
| `/api/account/v1/sessions/revoke-others` | POST |
| `/api/account/v1/sessions/{id}/revoke` | POST |
| `/api/account/v1/signin-activity` | GET |
| `/api/account/v1/summary` | GET |
| `/api/account/v1/trusted-devices` | GET |
| `/api/account/v1/trusted-devices/revoke-all` | POST |
| `/api/account/v1/trusted-devices/{id}/revoke` | POST |
| `/api/account/v1/upstream-oauth/connections` | GET |
| `/api/account/v1/upstream-oauth/connections/{connector_id}` | DELETE |
| `/api/account/v1/upstream-oauth/connections/{connector_id}/authorize` | POST |
| `/api/admin/v1/access-review-plans` | GET, POST |
| `/api/admin/v1/access-review-plans/{plan_id}` | DELETE, PUT |
| `/api/admin/v1/access-review-plans/{plan_id}/reviews` | GET |
| `/api/admin/v1/agent-delegations` | GET |
| `/api/admin/v1/agent-guardrail-default` | DELETE, GET, PUT |
| `/api/admin/v1/agent-inventory` | GET |
| `/api/admin/v1/agent-observations` | GET |
| `/api/admin/v1/agent-observations/import` | POST |
| `/api/admin/v1/agent-observations/{observation_id}/confirm` | POST |
| `/api/admin/v1/agent-observations/{observation_id}/exclude` | POST |
| `/api/admin/v1/agent-observations/{observation_id}/reopen` | POST |
| `/api/admin/v1/agents` | GET, POST |
| `/api/admin/v1/agents/{agent_id}` | DELETE, GET, PATCH |
| `/api/admin/v1/agents/{agent_id}/access-summary` | GET |
| `/api/admin/v1/agents/{agent_id}/credentials` | POST |
| `/api/admin/v1/agents/{agent_id}/credentials/{client_id}` | DELETE |
| `/api/admin/v1/agents/{agent_id}/disable` | POST |
| `/api/admin/v1/agents/{agent_id}/enable` | POST |
| `/api/admin/v1/agents/{agent_id}/guardrail-policy` | DELETE, GET, PUT |
| `/api/admin/v1/agents/{agent_id}/kill` | POST |
| `/api/admin/v1/agents/{agent_id}/sign-in-policy` | GET, PUT |
| `/api/admin/v1/api-tokens` | GET, POST |
| `/api/admin/v1/api-tokens/{id}` | DELETE |
| `/api/admin/v1/application-categories` | GET, POST |
| `/api/admin/v1/application-categories/{id}` | DELETE, PATCH |
| `/api/admin/v1/application-templates` | GET |
| `/api/admin/v1/applications` | GET, POST |
| `/api/admin/v1/applications/from-template` | POST |
| `/api/admin/v1/applications/microsoft-365` | POST |
| `/api/admin/v1/applications/{id}` | DELETE, GET, PATCH |
| `/api/admin/v1/applications/{id}/assignments` | GET, POST |
| `/api/admin/v1/applications/{id}/assignments/{subject_type}/{subject_id}` | DELETE |
| `/api/admin/v1/applications/{id}/categories` | PUT |
| `/api/admin/v1/applications/{id}/icon` | DELETE, POST |
| `/api/admin/v1/applications/{id}/oidc` | PATCH |
| `/api/admin/v1/applications/{id}/oidc/client-secrets` | POST |
| `/api/admin/v1/applications/{id}/oidc/client-secrets/{credential_id}` | DELETE |
| `/api/admin/v1/applications/{id}/oidc/rotate-secret` | POST |
| `/api/admin/v1/applications/{id}/provisioning` | DELETE, GET, PATCH, POST |
| `/api/admin/v1/applications/{id}/provisioning/on-demand` | POST |
| `/api/admin/v1/applications/{id}/provisioning/resume` | POST |
| `/api/admin/v1/applications/{id}/provisioning/tasks` | GET |
| `/api/admin/v1/applications/{id}/provisioning/tasks/{task_id}` | GET |
| `/api/admin/v1/applications/{id}/provisioning/tasks/{task_id}/retry` | POST |
| `/api/admin/v1/applications/{id}/provisioning/test` | POST |
| `/api/admin/v1/applications/{id}/saml` | PATCH |
| `/api/admin/v1/applications/{id}/sign-in-policy` | GET, PUT |
| `/api/admin/v1/applications/{id}/wsfed` | PATCH |
| `/api/admin/v1/audit-events/{id}` | GET |
| `/api/admin/v1/clients` | GET, POST |
| `/api/admin/v1/clients/{client_id}` | DELETE, GET, PATCH |
| `/api/admin/v1/consents` | GET |
| `/api/admin/v1/consents/{sub}/{client_id}` | DELETE, GET |
| `/api/admin/v1/cross-app-access/issue-policies` | GET, POST |
| `/api/admin/v1/cross-app-access/issue-policies/{id}` | DELETE |
| `/api/admin/v1/cross-app-access/redeem-policies` | GET, POST |
| `/api/admin/v1/cross-app-access/redeem-policies/{id}` | DELETE |
| `/api/admin/v1/data-keys/health` | GET |
| `/api/admin/v1/default-sign-in-policy` | GET, PUT |
| `/api/admin/v1/directory-connectors` | GET, POST |
| `/api/admin/v1/directory-connectors/{connector_id}` | GET |
| `/api/admin/v1/directory-connectors/{connector_id}/delegated-authentication` | PUT |
| `/api/admin/v1/directory-connectors/{connector_id}/delegated-authentication/test` | POST |
| `/api/admin/v1/directory-connectors/{connector_id}/delegated-authentication/users/{user_id}` | DELETE, PUT |
| `/api/admin/v1/directory-connectors/{connector_id}/deletion-thresholds` | PUT |
| `/api/admin/v1/directory-connectors/{connector_id}/disable` | POST |
| `/api/admin/v1/directory-connectors/{connector_id}/enrollment-tokens` | POST |
| `/api/admin/v1/directory-connectors/{connector_id}/ingestion-runs` | GET |
| `/api/admin/v1/directory-connectors/{connector_id}/ingestion-runs/{run_id}` | GET |
| `/api/admin/v1/directory-connectors/{connector_id}/ingestion-runs/{run_id}/approve` | POST |
| `/api/admin/v1/directory-connectors/{connector_id}/ingestion-runs/{run_id}/candidates` | GET |
| `/api/admin/v1/directory-connectors/{connector_id}/ingestion-runs/{run_id}/discard` | POST |
| `/api/admin/v1/groups` | GET, POST |
| `/api/admin/v1/groups/{group_id}` | DELETE, GET, PATCH |
| `/api/admin/v1/groups/{group_id}/agent-members/{agent_id}` | DELETE, POST |
| `/api/admin/v1/groups/{group_id}/dynamic-rule` | PUT |
| `/api/admin/v1/groups/{group_id}/dynamic-rule/disable` | POST |
| `/api/admin/v1/groups/{group_id}/dynamic-rule/enable` | POST |
| `/api/admin/v1/groups/{group_id}/members/{user_sub}` | DELETE, POST |
| `/api/admin/v1/groups/{group_id}/role-delegation` | PUT |
| `/api/admin/v1/identity-providers` | GET, POST |
| `/api/admin/v1/identity-providers/metadata-preview` | POST |
| `/api/admin/v1/identity-providers/{provider_id}` | DELETE, PUT |
| `/api/admin/v1/identity-providers/{provider_id}/activate` | POST |
| `/api/admin/v1/identity-providers/{provider_id}/disable` | POST |
| `/api/admin/v1/identity-providers/{provider_id}/mapping-preview` | POST |
| `/api/admin/v1/identity-providers/{provider_id}/test` | POST |
| `/api/admin/v1/integration-endpoints` | GET |
| `/api/admin/v1/jobs` | GET |
| `/api/admin/v1/jobs/{job_id}` | GET |
| `/api/admin/v1/jobs/{job_id}/cancel` | POST |
| `/api/admin/v1/keys` | GET |
| `/api/admin/v1/keys/health` | GET |
| `/api/admin/v1/keys/rotate` | POST |
| `/api/admin/v1/keys/{kid}` | GET |
| `/api/admin/v1/keys/{kid}/disable` | POST |
| `/api/admin/v1/lifecycle-workflow-runs/{run_id}` | GET |
| `/api/admin/v1/lifecycle-workflow-runs/{run_id}/retry` | POST |
| `/api/admin/v1/lifecycle-workflows` | GET, POST |
| `/api/admin/v1/lifecycle-workflows/{workflow_id}` | DELETE, GET, PUT |
| `/api/admin/v1/lifecycle-workflows/{workflow_id}/disable` | POST |
| `/api/admin/v1/lifecycle-workflows/{workflow_id}/enable` | POST |
| `/api/admin/v1/lifecycle-workflows/{workflow_id}/runs` | GET |
| `/api/admin/v1/mcp-assignments` | GET, POST |
| `/api/admin/v1/mcp-assignments/check` | POST |
| `/api/admin/v1/mcp-gateways` | GET, POST |
| `/api/admin/v1/mcp-gateways/{id}` | DELETE, GET, PATCH |
| `/api/admin/v1/mcp-gateways/{id}/upstreams/{path}/tool-discovery` | POST |
| `/api/admin/v1/mcp-resource-servers` | GET, POST |
| `/api/admin/v1/mcp-resource-servers/{id}` | DELETE, GET, PATCH |
| `/api/admin/v1/policy/roles` | GET |
| `/api/admin/v1/provisioning/connections` | GET |
| `/api/admin/v1/roles` | GET, POST |
| `/api/admin/v1/roles/{role_id}` | DELETE, PATCH |
| `/api/admin/v1/saml/idp-profiles` | GET, POST |
| `/api/admin/v1/saml/idp-profiles/{profile_id}` | DELETE, PUT |
| `/api/admin/v1/saml/service-providers` | DELETE, GET, POST |
| `/api/admin/v1/settings` | GET, PATCH |
| `/api/admin/v1/shared-signals/streams` | GET |
| `/api/admin/v1/shared-signals/streams/receiver` | POST |
| `/api/admin/v1/shared-signals/streams/transmitter` | POST |
| `/api/admin/v1/shared-signals/streams/{stream_id}` | DELETE, GET, PATCH |
| `/api/admin/v1/shared-signals/streams/{stream_id}/deliveries` | GET |
| `/api/admin/v1/shared-signals/streams/{stream_id}/deliveries/redeliver` | POST |
| `/api/admin/v1/shared-signals/streams/{stream_id}/disable` | POST |
| `/api/admin/v1/shared-signals/streams/{stream_id}/enable` | POST |
| `/api/admin/v1/system/audit-events/{id}` | GET |
| `/api/admin/v1/system/jobs` | GET |
| `/api/admin/v1/system/jobs/{job_id}` | GET |
| `/api/admin/v1/system/jobs/{job_id}/cancel` | POST |
| `/api/admin/v1/tenant/branding` | PATCH |
| `/api/admin/v1/tenant/branding/assets/{kind}` | DELETE, POST |
| `/api/admin/v1/tenant/group-attribute-schema` | GET, PUT |
| `/api/admin/v1/tenant/notification-templates` | GET |
| `/api/admin/v1/tenant/notification-templates/{template_key}/{locale}` | DELETE, GET, PUT |
| `/api/admin/v1/tenant/notification-templates/{template_key}/{locale}/preview` | POST |
| `/api/admin/v1/tenant/notification-templates/{template_key}/{locale}/test` | POST |
| `/api/admin/v1/tenant/user-attribute-schema` | GET, PUT |
| `/api/admin/v1/tenants` | GET, POST |
| `/api/admin/v1/tenants/{target_tenant_id}` | GET, PATCH |
| `/api/admin/v1/tenants/{target_tenant_id}/data-key/rotate` | POST |
| `/api/admin/v1/tenants/{target_tenant_id}/data-key/versions/{version}/disable` | POST |
| `/api/admin/v1/tenants/{target_tenant_id}/disable` | POST |
| `/api/admin/v1/tenants/{target_tenant_id}/enable` | POST |
| `/api/admin/v1/tenants/{target_tenant_id}/endpoint-style` | PUT |
| `/api/admin/v1/tenants/{target_tenant_id}/quota` | PUT |
| `/api/admin/v1/upstream-oauth/connectors` | GET, POST |
| `/api/admin/v1/upstream-oauth/connectors/{id}` | DELETE, GET, PATCH |
| `/api/admin/v1/upstream-oauth/discoveries` | POST |
| `/api/admin/v1/users` | GET, POST |
| `/api/admin/v1/users/{sub}` | DELETE, GET, PATCH |
| `/api/admin/v1/users/{sub}/authenticator-reset` | POST |
| `/api/admin/v1/users/{sub}/disable` | POST |
| `/api/admin/v1/users/{sub}/enable` | POST |
| `/api/admin/v1/users/{sub}/groups` | GET |
| `/api/admin/v1/users/{sub}/mfa-enrollment-bypass` | DELETE, POST |
| `/api/admin/v1/users/{sub}/required-actions` | POST |
| `/api/admin/v1/users/{sub}/required-actions/{action}` | DELETE |
| `/api/admin/v1/users/{sub}/restore` | POST |
| `/api/admin/v1/users/{sub}/sessions` | GET |
| `/api/admin/v1/users/{sub}/sessions/revoke-all` | POST |
| `/api/admin/v1/users/{sub}/sessions/{id}/revoke` | POST |
| `/api/admin/v1/users/{sub}/signin-activity` | GET |
| `/api/admin/v1/workload-identity/bindings/{binding_id}` | DELETE, PATCH |
| `/api/admin/v1/workload-identity/bindings/{binding_id}/disable` | POST |
| `/api/admin/v1/workload-identity/bindings/{binding_id}/enable` | POST |
| `/api/admin/v1/workload-identity/issuer-metadata` | POST |
| `/api/admin/v1/workload-identity/trust-bundles` | GET, POST |
| `/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}` | DELETE, GET, PATCH |
| `/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/bindings` | GET, POST |
| `/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/bindings/preview` | POST |
| `/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/disable` | POST |
| `/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/enable` | POST |
| `/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/refresh` | POST |
| `/api/admin/v1/workload-identity/wag-providers` | GET, POST |
| `/api/admin/v1/workload-identity/wag-providers/{provider_id}` | GET, PATCH |
| `/api/admin/v1/workload-identity/wag-settings` | GET, PUT |
| `/api/admin/v1/wsfed/entra-federations/{application_id}/domains` | GET, POST |
| `/api/admin/v1/wsfed/entra-federations/{application_id}/domains/{domain_name}` | DELETE, GET |
| `/api/admin/v1/wsfed/entra-federations/{application_id}/domains/{domain_name}/observations` | POST |
| `/api/admin/v1/wsfed/relying-parties` | DELETE, GET, POST |
| `/api/upstream-oauth/v1/callback/{connector_id}` | GET |
| `/api/upstream-oauth/v1/clients/{connector_id}` | GET |
| `/application-icons/{application_id}/{id}` | GET |
| `/directory-connector/v1/encryption-capability` | PUT |
| `/directory-connector/v1/enrollment` | POST |
| `/directory-connector/v1/heartbeat` | POST |
| `/directory-connector/v1/ingestion-runs` | POST |
| `/directory-connector/v1/ingestion-runs/{run_id}/complete` | POST |
| `/directory-connector/v1/ingestion-runs/{run_id}/group-batches` | POST |
| `/directory-connector/v1/ingestion-runs/{run_id}/user-batches` | POST |
| `/directory-connector/v1/password-challenges` | POST |
| `/directory-connector/v1/password-challenges/{challenge_id}/result` | POST |
| `/mcp/{path}` | POST |
| `/register` | POST |
| `/scim/v2/Groups` | GET, POST |
| `/scim/v2/Groups/{id}` | DELETE, GET, PATCH, PUT |
| `/scim/v2/ResourceTypes` | GET |
| `/scim/v2/Schemas` | GET |
| `/scim/v2/ServiceProviderConfig` | GET |
| `/scim/v2/Users` | GET, POST |
| `/scim/v2/Users/{id}` | DELETE, GET, PATCH, PUT |
| `/ssf/status` | GET, POST |
| `/ssf/stream` | DELETE, GET, PATCH, POST, PUT |
| `/ssf/streams/{stream_id}/events` | POST |
| `/ssf/verify` | POST |

## `interactive_auth`

経路の数：61

| 経路 | メソッド |
| --- | --- |
| `/.well-known/oauth-authorization-server` | GET |
| `/.well-known/oauth-protected-resource` | GET |
| `/.well-known/oauth-protected-resource/mcp/{path}` | GET |
| `/.well-known/oauth-protected-resource/realms/{tenant_id}/mcp/{path}` | GET |
| `/.well-known/openid-configuration` | GET |
| `/.well-known/ssf-configuration` | GET |
| `/.well-known/ssf-configuration/realms/{tenant_id}` | GET |
| `/api/account/v1/step-up/complete` | POST |
| `/api/account/v1/step-up/start` | POST |
| `/api/account/v1/step-up/webauthn/challenge` | POST |
| `/api/auth/account` | GET |
| `/api/auth/change-password` | POST |
| `/api/auth/consent` | POST |
| `/api/auth/device` | GET, POST |
| `/api/auth/federation/oidc/callback` | GET |
| `/api/auth/federation/providers` | GET |
| `/api/auth/federation/saml/callback` | POST |
| `/api/auth/federation/start` | GET |
| `/api/auth/forgot-password` | POST |
| `/api/auth/login` | POST |
| `/api/auth/mfa/enrollment/totp/confirm` | POST |
| `/api/auth/mfa/enrollment/totp/start` | POST |
| `/api/auth/negotiate` | GET, POST |
| `/api/auth/password-reset-context` | GET |
| `/api/auth/recovery-code` | POST |
| `/api/auth/reset-password` | POST |
| `/api/auth/totp` | POST |
| `/api/auth/transaction` | GET |
| `/api/auth/webauthn` | POST |
| `/api/auth/webauthn/challenge` | POST |
| `/api/branding` | GET |
| `/authorize` | GET, POST |
| `/authorize/response` | GET |
| `/authorize/resume` | GET |
| `/bc-authorize` | POST |
| `/device_authorization` | POST |
| `/end_session` | GET, POST |
| `/federationmetadata/2007-06/federationmetadata.xml` | GET |
| `/introspect` | POST |
| `/jwks` | GET |
| `/par` | POST |
| `/resource-access/approval` | POST |
| `/revoke` | POST |
| `/saml/idp/{profile_id}/metadata` | GET |
| `/saml/idp/{profile_id}/signing-certificate.pem` | GET |
| `/saml/idp/{profile_id}/slo` | GET, POST |
| `/saml/idp/{profile_id}/sso` | GET, POST |
| `/saml/metadata` | GET |
| `/saml/signing-certificate.pem` | GET |
| `/saml/slo` | GET, POST |
| `/saml/sso` | GET, POST |
| `/session/check` | GET |
| `/tenant-branding-assets/{kind}/{id}` | GET |
| `/token` | POST |
| `/trust/mex` | GET |
| `/trust/usernamemixed` | POST |
| `/userinfo` | GET, POST |
| `/wsfed` | GET |
| `/wsfed/entra/{application_id}` | GET |
| `/wsfed/entra/{application_id}/trust/mex` | GET |
| `/wsfed/entra/{application_id}/trust/usernamemixed` | POST |

## `infrastructure`

経路の数：5

| 経路 | メソッド |
| --- | --- |
| `/health` | GET |
| `/livez` | GET |
| `/metrics` | GET |
| `/readyz` | GET |
| `/startupz` | GET |
