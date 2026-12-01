---
status: completed
---

# 動的登録でログアウト後の戻り先を登録できるようにする

動的クライアント登録が `post_logout_redirect_uris` を受け付けて保存と応答に含め、RP-Initiated Logout はこの一覧とだけ完全一致で照合するようにした（REQ-OAUTH2-016、REQ-OAUTH2-023、OIDC-LOGOUT-REDIRECT）。
認可用の `redirect_uris` だけにある URI は 400 の `invalid_request` で拒否し、セッションを失効させない。
新しい登録の戻り先はホストのある HTTPS に限り、省略時は空の一覧にする。
PostgreSQL には NULL を許す列を足し、`infra/schema/data-migrations/2026-12-02-copy-post-logout-redirect-uris.sql` が NULL の旧版の行にだけ `redirect_uris` を一度複製する。スキーマ適用の後、新しい API の起動前に実行する。
管理 API と CIMD は対象外のまま、管理 API の要求の型には項目を足さなかった。契約ドリフト検査は埋め込み構造体の項目を展開するようにした。
`mise run test-conformance` のログアウト正常系は、計画の組み込みを扱う wi-48901 で確かめる。
