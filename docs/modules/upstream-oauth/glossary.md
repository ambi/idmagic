# UpstreamOAuth の用語集

| 用語 | 定義 | 別名 |
|---|---|---|
| Connector | 管理者が定義する外部サービスの設定。認可とトークンのエンドポイント、クライアントの資格情報、許可するスコープを持つ。 | コネクタ |
| Connection | 一人の User と一つの Connector の組に対して最大 1 件だけ存在する、上流のトークン一式と付与スコープの記録。 | 接続 |
| Delegated Token | Token Exchange で発行され、サブジェクトが User で、`act` を持ち、`agent_id` か `agent_chain` に Agent を持つ IdMagic のアクセストークン。 | 代行トークン |
