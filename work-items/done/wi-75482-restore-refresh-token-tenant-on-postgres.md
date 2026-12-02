---
status: completed
---

# PostgreSQL のリフレッシュトークンが発行したテナントを保つ

PostgreSQL の `GetRefreshTokenByHash` が所有するクライアントの `tenant_id` を結合して返し、読み出したリフレッシュトークンが発行したテナントを持つようにした。
これまで PostgreSQL の構成では、テナントの照合（REQ-OAUTH2-034）で `refresh_token` のグラントが常に `invalid_grant` になっていた（REQ-OAUTH2-006）。
メモリと PostgreSQL の共有契約が、読み出した記録のテナントを検査する。
`refresh_tokens` への `tenant_id` 列の追加はスキーマとデータ移行を要するので見送った。
適合試験の `oidcc-refresh-token` での確認は、PostgreSQL のスタックを導入する wi-34884 で行う。
