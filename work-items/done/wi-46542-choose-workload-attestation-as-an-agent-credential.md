---
status: completed
---

# Agent の登録と資格情報で、公開鍵、JWKS の URL、ワークロードの証明を同じ選択肢として示す

- Agent の資格情報の画面で、新規作成の手段を「公開鍵」「JWKS の URL」「ワークロードの証明（SPIFFE の JWT-SVID）」の三つにした（REQ-IDMANAGEMENT-104）。ワークロードの証明では、有効な `spiffe` の信頼設定を選ぶか、その場で登録し、信頼設定、`spiffe_jwt` のクライアント、束縛、SPIFFE ID のパターンの関連付けを一度の送信で順に作る。途中で失敗したときは、完了した段階を保ったまま、失敗した段階から再試行する。
- Agent の登録の画面にも同じ選択肢を足した（REQ-IDMANAGEMENT-105）。信頼設定はサーバーが拒否しやすいので Agent より先に用意する。配置先へ渡す値には、クライアントの認証方式（`spiffe_jwt` か `private_key_jwt`）を含める。
- Kubernetes と OIDC の発行者は、鍵と同列の手段にしなかった。これらの証明は Token Exchange の `subject_token` であり、クライアント自身の鍵の認証が別に要るためである。同種の製品（Entra ID、Google Cloud、AWS）と比べ、2026-12-10 に利用者に諮って決めた。関連付けの節では、鍵による認証に加える条件として説明する。外部のトークンを `client_assertion` として受け付ける方式は wi-25054 に起票した。
- ワークロード ID の画面とページの分類（`Category`）を「ワークロードの発行者」に改め、ナビゲーションで Agent の直後へ移した（`WorkloadIdentityPages`、`AdminAgentPages` の宣言を更新）。
