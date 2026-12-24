# Feature: 受信側によるストリームの管理の例

## Rule: REQ-SHAREDSIGNALS-021 送信側の設定メタデータは、発行者に対応する二つの場所で同じ内容になる

### Example: EX-SHAREDSIGNALS-021-01 デフォルト以外のテナントのメタデータ

- Given 発行者が "https://idp.example/realms/acme" のテナントがある
- When 受信側が "https://idp.example/.well-known/ssf-configuration/realms/acme" と "https://idp.example/realms/acme/.well-known/ssf-configuration" を取得する
- Then 二つの応答は同じ内容である
- And `issuer` は "https://idp.example/realms/acme" である

## Rule: REQ-SHAREDSIGNALS-022 ストリームの管理は、許可した登録済みのクライアントが自身のストリームにだけ行える

### Example: EX-SHAREDSIGNALS-022-01 別のクライアントのストリームは存在しないものとして扱う

- Given クライアント "C1" と "C2" に `ssf.manage` を許可している
- And "C1" がストリーム "S1" を作っている
- When "C2" が "S1" を参照、更新、削除する
- Then 応答は 404 `ssf_stream_not_found` であり、"S1" は変わらない

### Example: EX-SHAREDSIGNALS-022-02 利用者のトークンでは管理できない

- Given 利用者 "alice" を主体とし `ssf.manage` を持つアクセストークンがある
- When そのトークンでストリームを作成する
- Then 応答は 401 `invalid_token` であり、ストリームは作られない

## Rule: REQ-SHAREDSIGNALS-023 受信側は一つのクライアントに一つのストリームを作り、設定を変えられる

### Example: EX-SHAREDSIGNALS-023-01 知らない種類は無視する

- When 受信側が `session-revoked` と知らない種類の URI を `events_requested` に指定してストリームを作成する
- Then 応答は 201 で、`events_delivered` は `session-revoked` の URI だけである
- And `events_requested` は受け取った二つの URI である

### Example: EX-SHAREDSIGNALS-023-02 二つ目の作成は拒否する

- Given クライアント "C1" がストリーム "S1" を持つ
- When "C1" が別のストリームを作成する
- Then 応答は 409 `ssf_stream_already_exists` であり、"S1" は変わらない

## Rule: REQ-SHAREDSIGNALS-024 受信側は自身のストリームを止めて再開できるが、管理者が止めたストリームは動かせない

### Example: EX-SHAREDSIGNALS-024-01 管理者が止めたストリーム

- Given 管理者が受信側のストリーム "S1" を無効化している
- When 受信側が "S1" を `enabled` にし、続けて "S1" を削除する
- Then どちらの応答も 403 `ssf_stream_held_by_administrator` である
- And "S1" は `disabled` のまま残る

## Rule: REQ-SHAREDSIGNALS-025 検証の要求は、要求の state を持つ検証イベントを一つ届ける

### Example: EX-SHAREDSIGNALS-025-01 続けて要求する

- Given 受信側のストリーム "S1" が `enabled` である
- When 受信側が `state` を "abc" として検証を要求し、60 秒以内にもう一度要求する
- Then 最初の応答は 204、二つ目の応答は 429 である
- And 受信側には、`state` が "abc" で `sub_id` が "S1" の検証イベントが一つだけ届く
