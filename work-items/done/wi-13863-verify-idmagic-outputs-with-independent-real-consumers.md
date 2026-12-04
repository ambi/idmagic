---
status: completed
---

# IdMagic が発行するものを、独立した実物の消費者で検証する

規範仕様の差分はない。
`mise run test-saml-consumers` を足し、IdMagic の HTTP ハンドラーが発行する SAML の Response（Assertion に署名、Response に署名）と HTTP-Redirect の LogoutResponse を、実装を共有しない node-saml 5.2.0 の SP の処理で判定するようにした。
出力は build tag `samlconsumers` の `TestExportOutputsForSAMLConsumers` が書き出し、判定は `tools/saml-consumers/` が一次資料の節を根拠に、拒否の理由まで照合する。
消費者は SimpleSAMLphp で試作した後、PHP を避ける判断で node-saml に替えた。node-saml が拒否しない `Destination` と `Recipient`、読まない IdP メタデータは判定から外した。
CI のゲートには入れず手動で実行する。既知の違反がなくなった時点で CI での実行を見直す。
Redirect の LogoutResponse がクエリに署名を持たない違反（saml-bindings-2.0-os 3.4.4.1）を見つけ、wi-29807 に起票した。WS-Federation の出力と IdP メタデータは、手元で動かせる独立した消費者がないため保留した。
手順と結果の読み方は `docs/development/saml-consumers.md` が定める。
