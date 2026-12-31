# 外部 IdP との連携

## 概要

この文書は、テナント単位の上流の OIDC と SAML の接続によるログインの仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 上流の接続の管理、外部 subject とローカルの User の関連付け、関連付けと JIT のポリシー、ログインセッションへの引き渡し |
| 行為者 | EndUser、本人（明示的な関連付けと解除）、テナント管理者 |
| 扱わないもの | 下流向けの SAML の IdP と WS-Federation の発行は、各プロトコルのモジュールが扱う。JIT で作る User の記録は `IdManagement` が扱う |

## モデル

ブローカーは、まず `FederatedIdentity` を通じて不変な外部 subject を解決する。
検証済みのメールアドレスによる関連付けを許すのは、接続に明示的なポリシーがあり、上流のクレームが検証済みで、テナントの中で一意に一致する場合だけである。
JIT は接続ごとに個別に有効にし、メールのドメインの許可リストでさらに絞り込める。
明示的な関連付けと解除にはステップアップ認証を求め、最後に残った利用可能なサインインの手段は取り除けない。

- **判断**：アイデンティティブローカーを Authentication に置く理由は、[ログインの時点のアイデンティティブローカーを Authentication に置く](../decisions.md#ログインの時点のアイデンティティブローカーを-authentication-に置く)。

## 状態遷移

### IdentityProviderConnectionLifecycle

上流との接続は、利用できる `Active` と経路を止めた `Disabled` を行き来し、削除で `Deleted` になる。作成直後は `Disabled` である。

`Active` の接続で信頼の根拠にあたる項目（プロトコル、issuer、クライアント ID、エンドポイント、署名の証明書など）を更新すると、接続は `Disabled` に戻る。メタデータの再取得の失敗や、信頼の根拠にあたらない項目の更新は状態を変えず、最後に成功した内容を保持する。

遷移の表の `IdentityProviderConnectionActivated` と `IdentityProviderConnectionDisabled` は遷移の契機の名前であり、ドメインイベントとしては発行しない。

<!-- spec:state-machine idmagic/authentication/testdata/IdentityProviderConnectionLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| Disabled | initial | 経路を止めている。作成直後はこの状態である |
| Active | — | 上流との接続を利用できる |
| Deleted | terminal | 接続を削除した。どの操作からも見えない |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| Active | IdentityProviderConnectionDisabled | — | Disabled |  |
| Active | 信頼の根拠の更新 | — | Disabled |  |
| Disabled | IdentityProviderConnectionActivated | — | Active |  |
| Active | 管理者による削除 | 連携した外部アイデンティティがない | Deleted |  |
| Disabled | 管理者による削除 | 連携した外部アイデンティティがない | Deleted |  |

| State | 外部 IdP のログイン | 接続の有効化 | 接続の無効化 | 接続の更新 | 接続の削除 |
| --- | --- | --- | --- | --- | --- |
| Disabled | 拒否：400 invalid_request | → Active | 何もしない | 何もしない | → Deleted（連携が残っていない）<br>拒否：409 connection_in_use（連携が残っている） |
| Active | 何もしない | 拒否：400 invalid_state | → Disabled | → Disabled（信頼の根拠を変える）<br>何もしない（信頼の根拠を変えない） | → Deleted（連携が残っていない）<br>拒否：409 connection_in_use（連携が残っている） |
| Deleted | 拒否：400 invalid_request | 拒否：404 not_found | 拒否：404 not_found | 拒否：404 not_found | 何もしない |

<!-- /spec:state-machine -->

## 操作

### 利用者による外部 IdP のログイン

#### REQ-AUTHENTICATION-001 外部 OIDC 認証は検証済みの subject を常に同じローカル User へ相関する

- 利用者が `Active` の接続を指定して外部 IdP のログインを始めたとき、Authentication は、`state`、`nonce`、PKCE を一度だけ使えるログインの試行として保存し、保存済みの設定の上流のエンドポイントへ 303 でリダイレクトする。
- 利用者がログインの一覧を要求したとき、Authentication は、`Active` の接続だけの識別子、表示名、プロトコルを返す。
- 上流のコールバックを受けたとき、Authentication は、認可コード、ID Token の署名、issuer、audience、時刻、nonce、または SAML の応答を、保存済みの設定で検証する。
- 上流の RS256 の ID Token が `kid` を省略し、JWK Set の署名に使える RSA 鍵（`use` が省略または `sig`）がちょうど一つのとき、Authentication は、その鍵で検証する。
- 上流の ID Token が `kid` を省略し、署名用の鍵の候補がないか複数のとき、Authentication は、コールバックを拒否する。
- 上流の ID Token に `kid` があるとき、Authentication は、一致する署名用の鍵を要求する。
- 上流の ID Token が数値の `exp` か `iat` を持たない場合、Authentication は、時刻の一致しないトークンとしてコールバックを拒否する。
- 上流の SAML の応答が、Response と Assertion のどちらか、または両方に、保存済みの署名証明書で検証できる署名を持つとき、Authentication は、署名で保護された唯一の Assertion から subject と属性を取り出す。
- 上流の SAML の応答が、Response にも Assertion にも署名を持たないか、検証できない署名を持つか、Assertion をちょうど一つ持たない場合、Authentication は、署名の一致しない応答として拒否する。
- 検証済みの外部 subject に既存の関連付けがあるとき、Authentication は、同じテナント、プロバイダー、外部 subject の関連付けから同じローカルの User を解決する。
- 未連携の外部 subject で、接続の JIT が有効でメールのドメインが許可リストに合うとき、Authentication は、クレームの対応付けに従ってローカルの User と `FederatedIdentity` を作り、`FederatedIdentityLinked` を発行する。
- JIT で User を作るとき、Authentication は、User と `FederatedIdentity` を一緒に確定し、途中で失敗するとどちらも残さず、次のログインで両方を作り直せるようにする。
- ローカルの User を解決したとき、Authentication は、`amr` に `federated` を持つログインセッションを作ってセッションの Cookie を発行し、`FederatedAuthenticated` を発行し、元の認可のトランザクションへ 303 で戻す。
- 存在しないか `Active` でない接続のログインを要求されたか、`return_to` が不正な場合、Authentication は、400 と `invalid_request` で拒否する。
- 上流へのログインを始められない場合、Authentication は、400 と `federation_failed` で拒否する。
- `state` か応答のないコールバックを受けた場合、Authentication は、400 と `invalid_request` で拒否する。
- `state`、`nonce`、issuer、audience、署名、時刻のどれかが一致しないか、同じ `state` かトークンの応答が再利用された場合、Authentication は、401 と `federation_failed` で拒否し、ログインセッションも関連付けも作らず、`FederatedLoginRejected` を発行する。
- 解決した User が `Active` でない場合、Authentication は、401 と `federation_failed` で拒否し、ログインセッションを作らない。
- **例**：EX-AUTHENTICATION-001-01、EX-AUTHENTICATION-001-02、EX-AUTHENTICATION-001-03、EX-AUTHENTICATION-001-04

#### REQ-AUTHENTICATION-002 検証済みメールアドレスによる自動リンクは明示ポリシーと一意な一致を要求する

- 接続の `linking_policy` が `VerifiedEmail` の間、上流の `email_verified` が true のメールアドレスがテナントの検証済みのメールアドレスと一意に一致する未連携の外部 subject でログインを完了したとき、Authentication は、既存の User に `FederatedIdentity` を作り、`FederatedIdentityLinked` を発行する。
- ポリシーが `None` か、メールアドレスが未検証か、一致が一意でなく、JIT でも User を作れない場合、Authentication は、401 と `federation_failed` で拒否し、関連付けもログインセッションも作らない。
- **例**：EX-AUTHENTICATION-002-01、EX-AUTHENTICATION-002-02

### 本人による外部アイデンティティの関連付けと解除

#### REQ-AUTHENTICATION-003 外部アイデンティティの明示的なリンクと解除はステップアップ認証を要求する

- **上位の要件**：[REQ-AUTHENTICATION-039](account-portal.md#本人によるステップアップ認証)
- 本人がステップアップ認証を経たセッションで関連付けを始め、未使用の外部 subject で上流の認証を完了したとき、Authentication は、その外部 subject を本人へ関連付け、`FederatedIdentityLinked` を発行し、アカウントのセキュリティの画面へ 303 で戻す。
- 本人が関連付けを一覧したとき、Authentication は、外部 subject を含めずに本人の関連付けを返す。
- 本人がステップアップ認証を経たセッションで関連付けの解除を要求したとき、Authentication は、204 を返し、その関連付けを消し、`FederatedIdentityUnlinked` を発行する。
- 本人が関連付けていないプロバイダーの解除を要求したとき、Authentication は、204 を返し、何も変えない。
- ステップアップ認証を満たさない関連付けか解除を受けた場合、Authentication は、REQ-AUTHENTICATION-039 の応答で拒否し、関連付けを変えない。
- 別の User に関連付けた外部 subject で関連付けを完了した場合、Authentication は、401 と `federation_failed` で拒否し、関連付けを変えない。
- 解除するとパスワードも他の外部アイデンティティも残らない場合、Authentication は、403 と `unlink_denied` で拒否し、関連付けを残す。
- **例**：EX-AUTHENTICATION-003-01、EX-AUTHENTICATION-003-02、EX-AUTHENTICATION-003-03

### 管理者による外部 IdP の接続の管理

#### REQ-AUTHENTICATION-025 外部 IdP 接続の管理は対話セッションに限る

- 管理者がブラウザーのログインセッションか管理ポータルのアクセストークンで接続を作成したとき、Authentication は、`Disabled` の接続を作り、201 と、クライアントシークレットの代わりに設定の有無を示す接続を返す。
- 管理者が接続を一覧したとき、Authentication は、200 と、クライアントシークレットの代わりに設定の有無を示す接続の一覧を返す。
- 管理者が信頼の根拠を変えずに接続を更新したとき、Authentication は、200 と接続を返し、状態を変えない。
- 管理者が `Active` の接続の信頼の根拠を更新したとき、Authentication は、200 と接続を返し、接続を `Disabled` にする。
- 管理者が `token_endpoint_auth_method` を省略して OIDC の接続を作成か更新したとき、Authentication は、`client_secret_basic` として保存して返す。
- 管理者が `Active` の接続のトークンエンドポイントの認証方式だけを更新したとき、Authentication は、信頼の根拠の更新として扱わず、状態を変えない。
- 管理者が SAML の署名の証明書を、PEM か、メタデータの `X509Certificate` と同じ見出しのない DER の base64 で送って接続を作成か更新したとき、Authentication は、同じ DER を正規の PEM で包んだ値を保存して返す。
- 管理者が接続を有効化か無効化したとき、Authentication は、204 を返し、状態遷移表のとおりに状態を変える。
- `Active` の接続の有効化を受けた場合、Authentication は、400 と `invalid_state` で拒否する。
- 管理者が接続の検査を要求したとき、Authentication は、200 と、設定と上流の検査の失敗の一覧を返す。
- 管理者がクレームの対応付けの試行を要求したとき、Authentication は、200 と正規化したクレームを返す。
- API アクセストークンで接続の参照か変更を要求された場合、Authentication は、トークンのスコープにかかわらず 403 と `insufficient_scope` で拒否する。
- 管理者が API アクセストークンでセッションと認証の情報の管理 API を要求したとき、Authentication は、`sessions:read` でセッションとサインイン履歴の参照を、`sessions:write` でセッションの失効を、`users:write` で MFA の登録の許可と認証器のリセットを許可する。
- 存在しない接続の更新、有効化、無効化、検査、試行を受けた場合、Authentication は、404 と `not_found` で拒否する。
- JSON として読めない本文か保存できない設定を受けた場合、Authentication は、400 と `invalid_request` で拒否する。
- SAML の接続の作成か更新で、一つの証明書として解析できない署名の証明書を受けた場合、Authentication は、400 と `invalid_request` で拒否し、接続を保存しない。
- クレームの対応付けを適用できない場合、Authentication は、400 と `invalid_mapping` で拒否する。
- **例**：EX-AUTHENTICATION-025-01、EX-AUTHENTICATION-025-02

#### REQ-AUTHENTICATION-041 Discovery は保存を伴わない設定の入力支援とする

- 管理者がブラウザーのログインセッションか管理ポータルのアクセストークンで HTTPS の issuer から OIDC のメタデータの候補を要求したとき、Authentication は、Discovery の文書と JWKS の検証を通った issuer、認可エンドポイント、トークンエンドポイント、JWKS URI、トークンエンドポイントの認証方式を 200 で返し、接続を作成も更新もしない。
- Discovery の `token_endpoint_auth_methods_supported` が省略されているか `client_secret_basic` を含む場合、Authentication は、候補の認証方式を `client_secret_basic` にする。
- Discovery の `token_endpoint_auth_methods_supported` が `client_secret_basic` を含まず `client_secret_post` を含む場合、Authentication は、候補の認証方式を `client_secret_post` にする。
- Discovery の `token_endpoint_auth_methods_supported` がどちらの方式も含まない場合、Authentication は、候補の認証方式を返さない。
- JSON として読めない本文か空の issuer を受けた場合、Authentication は、400 と `invalid_request` で拒否する。
- issuer の完全一致、取得先の検査、Discovery の取得、JWKS の取得、鍵の検証のいずれかが失敗した場合、Authentication は、400 と `metadata_invalid` で拒否し、保存済みの接続を変えない。
- API アクセストークンから候補の取得を要求された場合、Authentication は、スコープにかかわらず 403 と `insufficient_scope` で拒否する。
- 管理者が作成または編集フォームで候補を取得したとき、Authentication は、管理画面に候補を表示し、管理者が適用するまで入力を変えず、保存操作までは接続を保存しない。
- 候補の取得後にフォームの issuer またはプロトコルが変わった場合、Authentication は、管理画面でその候補を適用させない。
- **判断**：保存されるエンドポイントは管理者の設定だけとし、取得処理を別の書き手にしない。取得と検証はサーバーが行い、適用と保存は管理者が決める。

#### REQ-AUTHENTICATION-037 外部 IdP 接続は、利用者との連携が残っている間は削除できない

- 管理者が連携の残っていない接続を削除したとき、Authentication は、204 を返し、接続を `Deleted` にし、以後の一覧に含めない。
- 管理者が存在しない接続の削除を要求したとき、Authentication は、204 を返し、何も変えない。
- 連携した外部アイデンティティが残る接続の削除を受けた場合、Authentication は、409 と `connection_in_use` で拒否し、接続も連携も残す。
- **例**：EX-AUTHENTICATION-037-01、EX-AUTHENTICATION-037-02

## セキュリティ上の考慮

上流の IdP から受け取ったものは、すべて信頼しない。
ログインの要求が使うのは保存済みのプロバイダーとエンドポイントの設定だけであり、ブラウザーから任意の Discovery の URL やトークンの URL を指定することはできない。
クライアントシークレットはデータベースに保存せず `secret_reference` だけを持ち、外部のトークンと SAML の Assertion はログインの時点で検証したうえで保持しない。

外部 IdP の接続の管理 API は、API アクセストークンからは到達できない、対話のセッションに限る操作とする。
理由は、[外部 IdP の接続の管理を対話のセッションに限る](../decisions.md#外部-idp-の接続の管理を対話のセッションに限る)。

## 実現方式

### アーキテクチャ

`federation/` はアイデンティティブローカーの機能である。
テナント単位の上流の OIDC と SAML の接続、外部 subject との関連付け、ログインの試行、プロトコルの検証、関連付けのポリシー、IdMagic のログインセッションへの引き渡しを担う。
IdManagement は JIT のために資格情報を持たないユーザーを作るが、ログインの時点の相関のポリシーは持たない。

プロトコルのアダプターは、上流の文書をすべて信頼できないものとして扱う。

| プロトコル | 検証 |
| --- | --- |
| OIDC | 保存済みの HTTPS の discovery のエンドポイント、PKCE 付きの Authorization Code、接続ごとに選ぶ `client_secret_basic`（デフォルト）か `client_secret_post` によるトークン要求の認証、`state`、`nonce`、issuer と audience と時刻の検査、制限した JWK のアルゴリズム |
| SAML | 相関の取れた AuthnRequest、XML の署名、issuer、destination、audience、subject confirmation、時刻、再送。要求していない IdP 起点のレスポンスと暗号化した Assertion は範囲の外とする |

上流の ID Token の検証は HTTP から切り離してあり、鍵の集合と時刻を引数で受け取る。
署名のアルゴリズムは RS256 に限り、kid が JWKS の鍵と一致し、issuer、audience、有効期限、nonce がすべて接続とログインの試行に一致することを求める。

クライアントシークレットは `secret_reference` だけで表し、実行時の解決器は `env:NAME` の参照を受け付ける。
生のシークレットも、上流のトークンやアサーションも、保存も返却もしない。
公開するプロバイダーの一覧に含めるのは、有効なプロバイダーの識別子、表示名、プロトコルだけである。

コールバックを検証した後、ブローカーは AMR に `federated` を含む通常の Authentication のセッションを作る。
OAuth の認可は `/authorize/resume` を通じて再開するので、アプリケーションのポリシー、必須の操作、同意、認可コードの発行は、ブローカーに複製せず `OAuth2` が担う。

### 検証

Discovery は、保存を伴わない設定の入力支援としてサーバーで取得と検証を行う。
取得結果と設定の保存を分けるため、取得中の管理者の編集を Discovery の保存が書き戻す窓はない。
管理画面は issuer ごとに候補の状態を持ち、issuer の変更と OIDC 以外への切り替えで候補を破棄する。

上流の ID Token の検証は、Go のネイティブのファジングの対象である。
ファジングは「こちらが署名していない ID Token を必ず拒否する」だけを表明し、正当なトークンの受理と、各主張の不一致による拒否は、表で駆動するテストが押さえる。
