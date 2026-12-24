# SharedSignals の標準仕様

## Security Event Token (SET)

RFC 8417 — https://www.rfc-editor.org/rfc/rfc8417.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8417-SET-SIGNED | required | MUST | SET は jti/iat/iss/aud/events を含む署名済み JWT として発行する。 |
| RFC8417-SET-VERIFY | required | MUST | 受信側は署名検証を通過した SET だけを反映し、検証失敗、未知の鍵、改ざんを検知した SET は反映せずにフェイルクローズで拒否して監査する。 |

## Subject Identifiers for Security Event Tokens

RFC 9493 — https://www.rfc-editor.org/rfc/rfc9493.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC9493-SUBID-FORMAT | partial | MUST | `format` メンバーを持つ Subject Identifier を受け取った場合、`format` の値でのみ種別を判定する。 |
| RFC9493-SUBID-SUPPORTED | partial | MUST | IdMagic が解釈する Subject Identifier の `format` は `iss_sub` と `opaque` であり、それ以外の `format` は主体を解決できないものとしてフェイルクローズで拒否する。 |
| RFC9493-SUBID-ISS-SUB | partial | MUST | `format=iss_sub` の `iss` は、受信ストリームに登録された `trusted_issuer` と完全一致しなければならず、一致しない `iss` は、SET の署名が正しくても主体を解決できないものとして拒否する。 |

## Shared Signals Framework

OpenID Shared Signals Framework 1.0 — https://openid.net/specs/openid-sharedsignals-framework-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| SSF10-SUB-ID | required | MUST | 送信する SET は最上位に `sub_id` を持ち、検証イベントと Stream Updated Event ではストリームの識別子を `id` とする `opaque` 形式にする。 |
| SSF10-METADATA | required | MUST | 発行者のホストとパスの間に `/.well-known/ssf-configuration` を挟んだ URL で設定メタデータを公開し、その `issuer` をストリームの設定の `iss` と SET の `iss` に一致させる（発行者の後に続ける URL でも同じ内容を返す）。 |
| SSF10-STREAM-CONFIG | partial | MUST | 受信側によるストリームの作成、参照、更新、置換、削除を受け付け、理解しない `events_requested` を無視し、一つの受信側の二つ目の作成を 409 で拒否する（配送方法は Push だけで、主体の追加と削除は提供しない）。 |
| SSF10-VERIFICATION | required | MUST | 検証の要求の `state` を、検証イベントでそのまま返す。 |
| SSF10-STREAM-UPDATED | partial | MUST | 受信側の要求によらずに状態を変えたときは Stream Updated Event を、状態を確定した後に非同期で送る（クライアントが許可を失った停止では送らない）。 |
| SSF10-RECEIVE-SUB-ID | partial | MUST | 最上位の `sub_id` が `iss_sub` または `opaque` の SET は、イベント内の `subject` を省略しても主体を解決して受理する（形式と発行者の検査は RFC9493-SUBID-FORMAT、RFC9493-SUBID-SUPPORTED、RFC9493-SUBID-ISS-SUB に従い、`complex` などの未対応の形式は拒否する）。 |
| SSF10-STATUS-NO-TRANSMIT | partial | MUST | `paused` と `disabled` のストリームへ、Stream Updated Event のほかのイベントを送らない（`paused` の間のイベントは保持して再開時に作成順に送り始めるが、再開後に失敗した配送の順序は保証しない）。 |

## CAEP Interoperability Profile

CAEP Interoperability Profile 1.0 draft 01 — https://openid.net/specs/openid-caep-interoperability-profile-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| CAEPINTEROP-RS256 | required | MUST | SET は 2048 ビット以上の鍵の RS256 で署名する。 |
| CAEPINTEROP-SUBJECT | required | MUST | 利用者と Agent の失効の主体を `iss_sub` 形式で送る。 |
| CAEPINTEROP-REASON-ADMIN | required | MUST | `session-revoked` は、空でない `reason_admin` を持つ。 |
| CAEPINTEROP-SCOPES | required | MUST | ストリームの参照に `ssf.read`、すべての管理に `ssf.manage` のスコープを使い、アクセストークンは `Authorization` ヘッダーでだけ受け取る。 |

## Push-Based Security Event Token (SET) Delivery Using HTTP

RFC 8935 — https://www.rfc-editor.org/rfc/rfc8935.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8935-PUSH-REQUEST | partial | MUST | 送信側のストリームの `delivery_endpoint` へ、SET の compact serialization だけを本文にして、`Content-Type: application/secevent+jwt` と `Accept: application/json` を付け、`Accept-Language` を付けない POST で送る。 |
| RFC8935-PUSH-RESPONSE | partial | MUST | SET の配送は、202 を含む 2xx の応答を成功とし、それ以外の状態コードは本文を読まずに失敗として再試行の対象にする。 |
