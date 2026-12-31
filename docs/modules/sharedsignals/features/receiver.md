# SET の受信

## 概要

この文書は、外部の送信側が受信のエンドポイントへ送る SET を検証し、失効エポックへ反映する仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | SET の署名と発行者の検証、`jti` の再利用の拒否、主体の解決、失効エポックの前進 |
| 行為者 | System（外部の送信側からの `/ssf/streams/{stream_id}/events` への要求） |
| 扱わないもの | 受信側のストリームの登録は[SSF ストリームの管理](stream.md)が扱う |

## モデル

受理した SET の最上位の `sub_id` から、失効を反映する対象のテナントの中のプリンシパルを決める。
最上位の `sub_id` が欠ける場合は、従来の送信側との互換性のために `events` クレーム内の `subject` から解決する。
両方がある場合はそれぞれを解決し、同じ種類、テナント、プリンシパルを指すときだけ受理する。
Agent の識別子とその束縛先クライアントの識別子は、同じ Agent に解決できれば一致とする。

| 主体の形式 | 解釈 |
| --- | --- |
| IdMagic 自身の送信側が使う独自の形式（`subject_type`、`tenant_id`、`principal_id`） | 名乗ったテナントとプリンシパル |
| RFC 9493 の `format=iss_sub` | `iss` が受信側のストリームの `trusted_issuer` と一致するときの `sub` |
| RFC 9493 の `format=opaque` | `id` |

形式は `format` のメンバーの有無で判別し、両方の形式を同時に満たす表現は受け付けない。
最上位の `sub_id` は RFC 9493 の形式だけを受け付け、独自形式はイベント内の `subject` だけで受け付ける。

RFC 9493 の形式は自身のテナントを名乗らないので、テナントは受信側のストリームが属するテナントで決まる。
識別子は Agent の識別子として解決し、一致しなければ Agent に束縛した `OAuth2Client` の識別子として、それでも一致しなければ User の識別子として解決する。
どちらでも解決できない場合は拒否する。

| 拒否の結果（`verification_result`） | 条件 |
| --- | --- |
| `rejected_signature` | 署名を登録した鍵で検証できない、未知の鍵、改ざんを検知した |
| `rejected_replay` | 同じ `jti` の SET をすでに受理している |
| `rejected_subject_unresolved` | 主体をストリームのテナントの中で解決できない |

## 操作

### 外部の送信側による SET の受信

#### REQ-SHAREDSIGNALS-010 RFC 9493 の Subject Identifier で送られた SET も主体を解決する

- 受信側のストリームが購読する `session-revoked` の SET を受理したとき、SharedSignals は、主体の Agent か User の失効エポックを進め、受理の記録を残し、202 を返し、`SecurityEventReceived` を発行する。
- 最上位の `sub_id` を持つ SET を受けたとき、SharedSignals は、イベント内の `subject` がなくても `sub_id` の Subject Identifier から主体を解決する。
- 最上位の `sub_id` が欠ける SET を受けたとき、SharedSignals は、イベント内の `subject` から、RFC 9493 の形式または IdMagic 独自の形式で主体を解決する。
- 最上位の `sub_id` とイベント内の `subject` の両方を受けたとき、SharedSignals は、それぞれの形式と発行者を検査し、解決後の種類、テナント、プリンシパルが一致することを確かめて受理する。
- 最上位の `sub_id` または存在するイベント内の `subject` が `null`、オブジェクト以外、不正な形式であるか、両方の解決結果が一致しない場合、SharedSignals は、400 と `security_event_rejected` で拒否し、`verification_result=rejected_subject_unresolved` の `SecurityEventRejected` を発行し、失効を反映しない。
- `iss` が受信側のストリームの `trusted_issuer` と一致する間、`format=iss_sub` の主体を受けたとき、SharedSignals は、`sub` をストリームのテナントの識別子として解決する。
- `format=opaque` の主体を受けたとき、SharedSignals は、`id` をストリームのテナントの識別子として解決する。
- 主体の識別子を解決するとき、SharedSignals は、まず Agent の識別子として、次に Agent に束縛した `OAuth2Client` の識別子として探し、失効を Agent の識別子で記録する。
- `session-revoked` の SET の主体が、どの Agent にも束縛先のクライアントにも一致せずテナントの User を指すとき、SharedSignals は、その User の失効エポックを進め、ログインセッションを終わらせる。
- `iss_sub` と `opaque` 以外の `format`、`trusted_issuer` と一致しない `iss`、どの Agent にも束縛先のクライアントにもテナントの User にも一致しない識別子、ほかのテナントを名乗る主体を受けた場合、SharedSignals は、400 と `security_event_rejected` で拒否し、`verification_result=rejected_subject_unresolved` の `SecurityEventRejected` を発行し、失効を反映しない。
- 64 KiB を超える SET を受けた場合、SharedSignals は、413 と `security_event_token_too_large` で拒否する。
- SET の受信を拒否するとき、SharedSignals は、RFC 8935 の `err` と `description` を持つ本文を返す。
- **例**：EX-SHAREDSIGNALS-010-01、EX-SHAREDSIGNALS-010-02、EX-SHAREDSIGNALS-010-03、EX-SHAREDSIGNALS-010-04、EX-SHAREDSIGNALS-010-05、EX-SHAREDSIGNALS-010-06、EX-SHAREDSIGNALS-010-07、EX-SHAREDSIGNALS-010-08

#### REQ-SHAREDSIGNALS-019 受信した SET の反映は、イベントの種類とストリームの購読で決まる

- 署名と発行者を検証した SET を受けたとき、SharedSignals は、`events` のイベントの種類と受信側のストリームの `event_types` から、次の表で反映を決める。

| イベントの種類 | ストリームの購読 | 反映 |
| --- | --- | --- |
| `session-revoked` | する | 主体を解決し、受理を記録し、失効させる（REQ-SHAREDSIGNALS-010） |
| `token-claims-change`、`credential-change`、`assurance-level-change` | する | 主体を解決し、失効させずに受理を記録する |
| `CaepEventType` の種類 | しない | 無視する |
| `CaepEventType` にない種類 | any | 無視する |

- 購読する `session-revoked` 以外の種類の SET を受理したとき、SharedSignals は、`reflected_at` のない受理の記録を残し、202 を返し、失効エポックを進めず、ログインセッションを終わらせず、`SecurityEventReceived` を発行しない。
- 購読しない種類か `CaepEventType` にない種類の SET を受けたとき、SharedSignals は、`jti` の再利用を照合せず、主体を解決せず、受信の記録を残さず、202 を返し、失効エポックを進めず、`SecurityEventRejected` を発行しない。
- **判断**：RFC 8935 §3 は関心のない SET を無視することを受信側に認める。拒否すると、送信側は配送を失敗として数え、ストリームを止めることがある。SSF の送信側では、購読外の種類を送るのは送信側の設定の誤りである。credential-change は資格情報の作成、変更、取り消し、削除の通知であり、送信側は要素の無効化のような日常の操作でも送るので、`change_type` によらず失効させない。失効させたい送信側は `session-revoked` を送る。
- **例**：EX-SHAREDSIGNALS-019-01、EX-SHAREDSIGNALS-019-02、EX-SHAREDSIGNALS-019-03、EX-SHAREDSIGNALS-019-04

#### REQ-SHAREDSIGNALS-003 署名が不正な SET は反映せずに拒否する

- 署名を登録した鍵で検証できないか、未知の鍵の SET か、改ざんした SET を受けた場合、SharedSignals は、400 と `security_event_rejected` で拒否し、`verification_result=rejected_signature` の `SecurityEventRejected` を発行し、失効エポックを変えない。
- 発行者が `trusted_issuer` と一致しないか、audience が受理する audience に含まれない SET を受けた場合、SharedSignals は、400 と `security_event_rejected` で拒否し、失効エポックを変えない。
- 存在しないストリーム、送信側のストリーム、受信側の設定のないストリームへ SET を受けた場合、SharedSignals は、400 と `security_event_rejected` で拒否し、失効エポックを変えない。
- **例**：EX-SHAREDSIGNALS-003-01

#### REQ-SHAREDSIGNALS-004 同じ jti の SET は一度だけ反映する

- 同じストリームで受理済みの `jti` の SET を受けた場合、SharedSignals は、400 と `security_event_rejected` で拒否し、`verification_result=rejected_replay` の `SecurityEventRejected` を発行し、失効エポックを変えない。
- `session-revoked` の SET の失効エポックを進められない場合、SharedSignals は、受理の記録も残さず、500 番台の応答を返し、同じ SET の再送を受理できるようにする。
- **例**：EX-SHAREDSIGNALS-004-01

#### REQ-SHAREDSIGNALS-005 発行者が一致しても他テナントのストリームでは受理しない

- SET の主体を解決するとき、SharedSignals は、受信側のストリームが属するテナントの中だけを探し、ほかのテナントのプリンシパルに作用しない。
- **例**：EX-SHAREDSIGNALS-005-01

## セキュリティ上の考慮

受信のエンドポイントは、ブラウザーのセッションを持たない外部の送信側が呼ぶため、管理 API の認証の経路には載せない。
代わりに、SET の署名が受信側のストリームに登録した `trusted_issuer` の鍵で検証できること、`jti` が未使用であること、主体がそのストリームのテナントの中で解決できることを、すべて満たしたときにだけ受理する。
一つでも満たさなければ、失効を反映せずに拒否する。

受理した SET が変えられるのは、対象の Agent か User の失効エポックと、User のログインセッションの終了だけである。
解決の探索の範囲は受信側のストリームが属するテナントを出ないので、ほかのテナントのプリンシパルを名乗る SET が届いても、そのテナントには作用しない。
