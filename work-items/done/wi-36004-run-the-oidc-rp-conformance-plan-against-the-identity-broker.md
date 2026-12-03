---
status: completed
---

# 外部の OIDC IdP を使う RP としての IdMagic を、適合試験で確かめる

規範の差分はない（`spec-diff` は main に対して変更なし）。
`mise run test-conformance` の 8 番目の計画に `oidcc-client-basic-certification-test-plan` を足した。
駆動は管理 API でスイートを発行者とする外部 IdP の接続を作り、試験ごとに Cookie を消した Chrome でサインインを始め、成立または `federation_failed` の拒否を判定する。
UserInfo を呼ばないため、それを待つだけの 6 件は Chrome でサインインの成立を確かめてから中断し、省略として一覧に載せた。
`iat` を欠く ID トークンでもサインインが成立する欠陥は wi-49700 に起票し、Chrome の判定の期待どおりの失敗として登録した。
`iss`、`aud`、`sub`、`nonce`、署名、`kid` の不正はすべて拒否された。
