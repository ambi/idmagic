# 代理実行

## 概要

この文書は、Agent が利用者の接続を使って外部 API を呼ぶ仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 呼び出しの認可、外向きの要求の制限、トークンの更新と再認可への遷移 |
| 行為者 | Gateway 宛ての本人のトークンを提示する MCP クライアント |
| 扱わないもの | トークンの検証と失効の判定は [OAuth2](../../oauth2/features/token.md) が、呼び出しごとの人の承認は対象としない |

## モデル

許可は次の論理積である。呼び出しのたびに評価し、結果を再利用しない。

1. Gateway が、提示されたアクセストークンの宛先、署名、有効期限、送信者制約と操作の権限を検証して許可した。
2. トークンの主体が本人であり、同じ発行者の `sub` が接続の持ち主と一致する。
3. コネクタが `active` である。
4. 本人の接続が `active` である。

送信先は、Gateway が登録した上流の URL から決め、呼び出し元に選ばせない（[REQ-UPSTREAMOAUTH-016](#req-upstreamoauth-016-マネージド型-mcp-の代理転送でも本人の接続を守り登録した上流にだけ送る)）。

## 操作

### Agent による代理実行

#### REQ-UPSTREAMOAUTH-008 モデルの論理積を満たす要求だけを、保管したトークンで上流へ送る (superseded by REQ-UPSTREAMOAUTH-016)

Gateway を通じた上流への転送へ置き換えた。

#### REQ-UPSTREAMOAUTH-009 要求の形を厳密に検証し、解釈の揺れる URL を拒否する

- `url` が絶対 URL の `https` でないか、利用者情報、フラグメントを含むか、パスに `.`、`..` のセグメント、`%2f`、`%5c`、バックスラッシュを含む場合、UpstreamOAuth は、400 と `invalid_request` で拒否する。
- 転送するとき、UpstreamOAuth は、MCP のメタデータ、Accept、Content-Type と保管したアクセストークンを上流へ送る。
- 本文が 1 MiB を超える場合、UpstreamOAuth は、上流へ送らず、Gateway に拒否を返す。

#### REQ-UPSTREAMOAUTH-010 外向きの要求は公開アドレスだけへ送り、リダイレクトを追わない

- 宛先かトークンエンドポイントのホストへ接続するとき、UpstreamOAuth は、解決したすべてのアドレスが公開アドレスであることを確かめる。
- 解決したアドレスに公開アドレスでないものがある場合、UpstreamOAuth は、送らずに 502 と `upstream_unreachable` を返す。
- 上流がリダイレクトを返したとき、UpstreamOAuth は、追わず、3xx を上流の結果として返す。
- 転送プロキシの設定があるとき、UpstreamOAuth は、[REQ-SYSTEM-038](../../system/features/startup-configuration.md#req-system-038-外向きの-http-通信は運用者の転送プロキシを検査済みの宛先に限って使う) の規則に従う。
- 上流が 30 秒以内に応答を終えない場合、UpstreamOAuth は、502 と `upstream_unreachable` を返す。

#### REQ-UPSTREAMOAUTH-011 上流の応答は上限の範囲で必要な項目だけを返す (superseded by REQ-MCPGATEWAY-004)

応答の転送と上限は Gateway が担う。

#### REQ-UPSTREAMOAUTH-014 上流の 401 では一度だけ更新して再送する (superseded by REQ-UPSTREAMOAUTH-016)

MCP の転送では上流の 401 を理由に再送しない。

### トークンの更新

#### REQ-UPSTREAMOAUTH-016 マネージド型 MCP の代理転送でも本人の接続を守り、登録した上流にだけ送る

- Gateway から検証済みの主体を受け取ったとき、UpstreamOAuth は、モデルの論理積を確かめ、満たした要求だけを転送する。
- Gateway が MCP の上流への転送を求めたとき、UpstreamOAuth は、Gateway が登録から渡した上流の URL だけに本人のトークンを送る。
- Gateway が REST の上流への転送を求めたとき、UpstreamOAuth は、登録した基底 URL の下の、管理者が公開した操作のメソッドとパスだけに本人のトークンを送る。
- コネクタが `resource` を持ち、上流の URL がその `resource` と同じオリジンの、同じパスか下のパスでない場合、UpstreamOAuth は、本人のトークンを送らず、Gateway に拒否を返す。
- REST の操作の引数が別のパスへ移る値を持つ場合、UpstreamOAuth は、転送の要求を受け取らず、本人のトークンを送らない。
- Gateway 宛てのトークンで本人の接続を使うとき、UpstreamOAuth は、`authorization_details` と `act` の有無を接続の利用条件にしない。
- コネクタが無効か、主体が本人を表さない場合、UpstreamOAuth は、上流へ送らず、Gateway に拒否を返し、理由を `UpstreamOAuthExecutionDenied` に記す。
- 転送を完了したとき、UpstreamOAuth は、接続の `last_used_at` を記録する。
- マネージド型 MCP の転送を許可したとき、UpstreamOAuth は、既存の単一飛行でトークンを更新し、上流の資格情報を注入して HTTP 応答をストリームとして開き、呼び出し元にトークンを返さない。
- マネージド型 MCP の上流が 401 を返した場合、UpstreamOAuth は、同じ要求を再送しない。
- マネージド型 MCP の本人の接続がないか再認可が必要な場合、UpstreamOAuth は、Gateway に接続不足と再認可の必要を区別して返し、上流へ送らない。
- マネージド型 MCP の上流が 401 を返したとき、UpstreamOAuth は、応答の本文を閉じ、上流による資格情報の拒否を Gateway へ返し、接続の状態を変えず、上流の本文と認証ヘッダーを返さない。
- MCP の転送を開始したとき、UpstreamOAuth は、REQ-UPSTREAMOAUTH-015 と同じ項目の `UpstreamOAuthExecutionPerformed` を発行する。
- **判断**：コネクタに送信先の規則を持たせない。送信先は上流の登録で決まっており、同じ値を二か所に入力させると、片方だけを直した登録が拒否される。スコープの不足は、上流が自身の操作に照らして拒む。
- **判断**：通常の代理実行と違い、要求ごとの承認が消費される。上流の 401 や結果不明を根拠に同じ操作を再送しない。

#### REQ-UPSTREAMOAUTH-012 更新は単一飛行で、回転した更新トークンを保存する

- アクセストークンの期限まで 60 秒未満の接続を使うとき、UpstreamOAuth は、上流へ送る前に更新する。
- 同じ接続の更新が重なったとき、UpstreamOAuth は、全プロセスを通じて上流の更新を一度に一つだけ行い、ほかの要求は結果を待って使う。
- 応答が新しい更新トークンを持つとき、UpstreamOAuth は、置き換えて保存する。
- 応答が更新トークンを持たないとき、UpstreamOAuth は、保存した更新トークンを維持する。
- 応答の `expires_in` が欠落するか 0 以下のとき、UpstreamOAuth は、アクセストークンの期限を持たない接続として保存する。
- 応答の `expires_in` が 365 日を超えるとき、UpstreamOAuth は、期限を 365 日後として保存する。
- 待機が 10 秒を超えた場合、UpstreamOAuth は、503 と `temporarily_unavailable` を返す。
- 更新中に接続が解除か再連携されていたとき、UpstreamOAuth は、更新の結果を保存しない。
- **判断**：`expires_in` が 0 以下の応答を期限切れとして保存すると、取得の直後から毎回の利用で更新が走るか、更新トークンがなければ再認可を求めることになる。期限のない接続は上流の 401 で更新する。

#### REQ-UPSTREAMOAUTH-013 上流の拒否だけが接続を再認可必須へ落とす

- 更新で上流が `invalid_grant` を返したとき、UpstreamOAuth は、接続を `reauthorization_required` にし、保管したトークンを消し、`UpstreamOAuthConnectionReauthorizationRequired` を発行し、409 と `connection_reauthorization_required` を返す。
- 期限切れの接続が更新トークンを持たないとき、UpstreamOAuth は、同じ遷移と応答を行う。
- 更新で上流が 5xx、`temporarily_unavailable`、`invalid_client`、`unauthorized_client`、不正な応答を返すか、通信に失敗した場合、UpstreamOAuth は、接続を変えず、503 と `temporarily_unavailable` を返す。
- **判断**：`invalid_client` を接続へ波及させない。コネクタの設定の誤りであり、利用者の再認可では直らないためである。

### 監査

#### REQ-UPSTREAMOAUTH-015 イベントにシークレットと本文を残さない

- 代理実行のイベントを発行するとき、UpstreamOAuth は、コネクタ、接続の本人、Agent、メソッド、オリジン、上流の状態コードだけを載せる。
- イベント、ログ、エラーの応答を出力するとき、UpstreamOAuth は、トークン、認可コード、`state`、要求と応答の本文、URL のパスとクエリを含めない。

## セキュリティ上の考慮

トークンの送信先は、管理者が登録した上流の URL と、REST の上流で公開した操作に限る。
応答本文は検査しないので、トークンを反射する上流を登録しないことは管理者の責任である（[リスク](../risks.md)）。

## 実現方式

更新のリースは 30 秒で、取得に失敗した要求は 200 ミリ秒ごとに接続を読み直す。
リースの保持者は `token_version` の一致を条件に結果を保存する。
