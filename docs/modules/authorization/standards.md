# AccessControl の標準仕様

## OpenID AuthZEN Authorization API

https://openid.net/specs/authorization-api-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| AUTHZEN-FGA-EVALUATION | required | MUST | 関係に基づく判定は `{subject, action, resource, context}` の評価に載せ、関係の成否は判定 context の事実として渡す。 |
| AUTHZEN-FGA-ACTOR-CHAIN | required | MUST | 代行チェーンは判定 context に明示的に載せ、各段のプリンシパル種別・識別子・有効性を分離して表す。 |
| AUTHZEN-FGA-FAIL-CLOSED | required | MUST | 評価器が判定を返せない、事実が欠けている、深さ上限に達した、ストアへ到達できないいずれの場合も許可へ退避しない。 |
| AUTHZEN-REMOTE-REQUEST | optional | MUST | リモートの PDP を使うとき、評価器は `/access/v1/evaluation` へ POST する JSON に subject、オブジェクトの action.name、resource.type と resource.id を載せ、空の resource.id も省略せず、主体とリソースの属性および判定 context を保持する（ローカル評価では外部へ送信しない）。 |
| AUTHZEN-REMOTE-DECISION | optional | MUST | リモートの PDP を使うとき、評価器は boolean の decision のみで許可を判定し、false には汎用の拒否理由 `remote_policy_denied` を返す（ローカル評価では規則表の判定を使う）。 |
| AUTHZEN-REMOTE-IGNORED-MEMBERS | optional | MUST | リモートの PDP の応答の context、独自の permit と reasons は、判定と公開の拒否理由へ写さない。 |
| AUTHZEN-REMOTE-FAIL-CLOSED | optional | MUST | リモートの PDP の応答の decision の欠落、null、型不正と、HTTP の異常応答と通信障害では許可しない。 |
| AUTHZEN-FGA-SEARCH | optional | MAY | 主体を固定してリソースを列挙する探索 (Search) を提供する。 |
| AUTHZEN-FGA-SEARCH-BOUNDED | optional | MAY | 探索 (Search) は上限つきの走査で行い、打ち切りを結果に示す。 |

## OAuth 2.0 Token Exchange

RFC 8693 — https://www.rfc-editor.org/rfc/rfc8693.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8693-FGA-ACTOR-AND | required | MUST | 代行トークンでの判定は、`sub` の主体と `act` チェーン上のすべての actor が同じ関係を持つときにだけ許可する（エージェントは代行するユーザーの権限を超えられない）。 |
