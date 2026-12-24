# UpstreamOAuth のページ

この文書は、UpstreamOAuth が主担当となるページの設計を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[UpstreamOAuth のモジュール設計](../README.md) / [UI 全体の索引](../../../reference/ui-pages/README.md)

## 外部サービス接続

| ページ | URL | 目的 |
| --- | --- | --- |
| [本人の外部サービス接続](account-connections.md) | `/account/connections` | 外部サービスとの接続と再認可、解除を管理する |
