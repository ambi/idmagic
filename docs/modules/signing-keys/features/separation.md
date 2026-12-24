# テナントと用途による鍵の分離

## 概要

この文書は、署名鍵をテナント、用途、スコープで分離し、公開する仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | テナントごとの JWKS、ID-JAG の専用の鍵、XML フェデレーションの署名の資格情報のテナントと用途による分離、ローテーションの間と再起動の後の検証の継続 |
| 行為者 | クライアントと RP（公開鍵の取得）、テナント管理者（ローテーション）、System 管理者（プロセスの再起動） |
| 扱わないもの | JWKS とメタデータの形式は `OAuth2`、`SAML`、`WS-Federation` が扱う |

## モデル

XML フェデレーションの鍵には、その公開鍵を含む自己署名の X.509 証明書を対応付ける。
証明書は公開のメタデータとして扱うが、秘密鍵は設定した提供元で保管する。
新しいメッセージには有効な鍵で署名し、期限内の検証用の証明書は、ローテーションの重複期間の間も SAML と WS-Federation のメタデータから参照できる。

- **判断**：パディングは用途で使い分け、JWT の署名には RSA-PSS を、XML Signature と X.509 の操作には PKCS#1 v1.5 を使う。後者のワイヤー形式が、RSA-PSS ではなく RSA-SHA256 を広告するからである。

## 操作

### マネージド型 Gateway の下流の証明

#### REQ-SIGNINGKEYS-014 マネージド型 Gateway の鍵はテナントと登録ごとに分離する

- マネージド型 Gateway が下流への証明を必要としたとき、SigningKeys は、`mcp_gateway_dpop` 用途と資源登録 ID の scope の専用鍵を使い、OAuth の署名、ID-JAG、XML の鍵を共用しない。
- マネージド型 Gateway の鍵を参照したとき、SigningKeys は、既存の鍵の提供元で保持した鍵を使い、公開 JWK だけを管理の応答に渡す。

### クライアントによる JWKS の取得

#### REQ-SIGNINGKEYS-004 テナントごとの JWKS は互いに分離される

- クライアントがテナントの JWKS を取得したとき、SigningKeys は、認証を求めず、そのテナントの `kid` だけを返し、ほかのテナントの `kid` を返さない。
- **例**：EX-SIGNINGKEYS-004-01

#### REQ-SIGNINGKEYS-013 ID-JAG の署名鍵は JWT の署名用の鍵と分離して RS256 で公開する

- テナントが ID-JAG に署名するとき、SigningKeys は、そのテナントの有効な `id_jag_signing` の鍵を RS256 で使い、`signing` の鍵を使わない。
- クライアントがテナントの JWKS を取得したとき、SigningKeys は、公開中の `id_jag_signing` の鍵を `alg` を RS256 として `signing` の鍵と並べて返す。
- 周期のバッチを実行するとき、SigningKeys は、`id_jag_signing` の鍵を `signing` の鍵と同じ周期と猶予で独立にローテーションする。
- 管理者が `usage` に `id_jag_signing` を指定して要求したとき、SigningKeys は、その用途の鍵の一覧、ローテーション、無効化を行う。
- OAuth2 がアクセストークンと ID Token を検証するとき、SigningKeys は、`id_jag_signing` の鍵を候補に含めない。
- **判断**：既存の鍵は JWKS で PS256 と宣言しており、ID-JAG の必須実装である RS256 を同じ `kid` で使えない。鍵を分けると、ID-JAG をほかの種類のトークンとして受理する経路もなくなる。

#### REQ-SIGNINGKEYS-015 RS256 の ID トークンは専用の鍵を使う

- OAuth2 が RS256 の ID トークンを発行するとき、SigningKeys は、テナントごとの `oidc_signing` の専用鍵を使い、PS256 の `signing` と ID-JAG の `id_jag_signing` の鍵を共用しない。
- クライアントがテナントの JWKS を取得したとき、SigningKeys は、公開中の `oidc_signing` の鍵を `alg` が RS256、`use` が sig の JWK として返す。
- 周期のバッチを実行するとき、SigningKeys は、作成済みの `oidc_signing` の鍵を、`signing` と同じ周期と猶予で独立にローテーションし、期限まで旧鍵を公開する。
- 管理者が `usage` に `oidc_signing` を指定したとき、SigningKeys は、その用途の一覧、ローテーション、無効化を行う。
- PostgreSQL または Vault の提供元から鍵を読み直したとき、SigningKeys は、同じ用途と方式を保つ。
- OAuth2 がアクセストークンを検証するとき、SigningKeys は、`oidc_signing` の鍵を検証の候補に含めない。

#### REQ-SIGNINGKEYS-017 SET は専用の鍵を使い、RS256 で公開する

- SharedSignals が SET に署名するとき、SigningKeys は、テナントの有効な `ssf_signing` の鍵を RS256 で使い、ほかの用途の鍵を使わない。
- クライアントがテナントの JWKS を取得したとき、SigningKeys は、公開中の `ssf_signing` の鍵を `alg` が RS256、`use` が sig の JWK として返す。
- 周期のバッチを実行するとき、SigningKeys は、`ssf_signing` の鍵を、`signing` と同じ周期と猶予で独立にローテーションし、期限まで旧鍵を公開する。
- 管理者が `usage` に `ssf_signing` を指定したとき、SigningKeys は、その用途の一覧、ローテーション、無効化を行う。
- PostgreSQL または Vault の提供元から鍵を読み直したとき、SigningKeys は、同じ用途と方式を保つ。
- OAuth2 がアクセストークンと ID Token を検証するとき、SigningKeys は、`ssf_signing` の鍵を候補に含めない。
- **判断**：SET と ID トークンはどちらも RS256 なので、鍵を共用すると、外部の受信側へ配った SET を ID トークンの `id_token_hint` として検証してしまう。

### テナントによる XML の署名

#### REQ-SIGNINGKEYS-005 XML フェデレーション署名資格情報はテナントと用途で分離される

- テナントが SAML の Assertion または WS-Federation のメッセージに署名するとき、SigningKeys は、そのテナントとスコープ（SAML のプロファイル）の有効な `xml_federation_signing` の鍵を使い、JWT の署名用の鍵とほかのテナントの鍵を使わない。
- XML フェデレーションの鍵を作るとき、SigningKeys は、その公開鍵を含む自己署名の X.509 証明書を対応付ける。
- 一つの SAML のプロファイルの鍵をローテーションしたとき、SigningKeys は、ほかのプロファイルと JWT の署名用の鍵を変えない。
- **例**：EX-SIGNINGKEYS-005-01

### 管理者による XML フェデレーションの鍵のローテーション

#### REQ-SIGNINGKEYS-006 XML フェデレーション鍵のローテーション中も既存の信頼関係を検証できる

- `xml_federation_signing` の用途の `default` のスコープに即時のローテーションを要求された場合、SigningKeys は、400 と `invalid_request` で拒否し、有効な鍵を変えない。
- 準備済みの鍵がある間、即時のローテーションを要求された場合、SigningKeys は、400 と `invalid_request` で拒否し、有効な鍵と準備済みの鍵を変えない。
- 管理者が XML 鍵の準備を要求したとき、SigningKeys は、新しい鍵を `Prepared` としてメタデータに公開し、有効な署名鍵とその期限を変えず、`SigningKeyPrepared` を発行する。
- `Prepared` の鍵がある間、管理者が準備を要求したとき、SigningKeys は、同じ準備済みの鍵を返し、鍵とイベントを増やさない。
- 管理者が XML 鍵の準備済みの `kid` と信頼の更新の確認を指定して切り替えを要求したとき、SigningKeys は、その鍵を `Active` にし、以前の有効な鍵を `Verifying` にし、旧鍵の重複期間（7 日）をその時刻から開始し、`SigningKeyRotated` を発行する。
- 指定した鍵が既に有効である間、管理者が同じ確認付きの切り替えを要求したとき、SigningKeys は、その鍵を返し、旧鍵の期限とイベントを変えない。
- `Prepared` でない有効でない鍵、未知の鍵、信頼の更新を確認しない切り替えを要求された場合、SigningKeys は、400 と `invalid_request` で拒否し、鍵とイベントを変えない。
- 管理者が準備済みの鍵を無効化したとき、SigningKeys は、その鍵を公開から除き、有効な署名鍵を変えない。
- 重複期間の間、SAML と WS-Federation のメタデータを取得されたとき、SigningKeys は、新旧の鍵の証明書を返す。
- 重複期間を過ぎた後、メタデータを取得されたとき、SigningKeys は、古い鍵の証明書を返さない。
- 管理者が共有 XML 鍵の画面を表示したとき、SigningKeys は、`xml_federation_signing` の用途の `default` のスコープの鍵ごとに、`kid`、`Active`、`Prepared`、`Verifying` の区別、証明書の SHA-256 のフィンガープリント、作成時刻、`Verifying` の鍵の公開の期限を表示し、秘密鍵を表示しない。
- 管理者が共有 XML 鍵の画面を表示したとき、SigningKeys は、同じ鍵を使う信頼先として、Entra のドメインと確認の状態、Entra の定型設定を持たない WS-Federation の RP、デフォルトの IdP プロファイルの SAML の SP を表示する。
- `Prepared` の鍵がある間、管理者が共有 XML 鍵の画面を表示したとき、SigningKeys は、その鍵の `kid` とフィンガープリントを表示し、Entra のドメインごとに `NextSigningCertificate` を含む更新のコマンドを表示する。
- いずれかの Entra のドメインの確認の状態が `matched` でないか、比べた次の署名証明書の拇印が準備済みの鍵のフィンガープリントと異なる間、SigningKeys は、画面の切り替えの操作を無効にする。
- Entra でない信頼先のどれかの登録の確認か、全体の信頼の更新の確認を管理者が選んでいない間、SigningKeys は、画面の切り替えの操作を無効にする。
- 管理者が共有 XML 鍵の画面を開いたとき、SigningKeys は、以前に選んだ確認を選ばれていない状態で表示する。
- 管理者が画面で切り替えを確定したとき、SigningKeys は、鍵と信頼先を読み直してから、確認した準備済みの `kid` と `trust_updated` を指定して切り替えを要求する。
- 確定のときに読み直した準備済みの `kid`、Entra のドメインと照合した次の拇印、信頼先の集合が確認の時点と異なる場合、SigningKeys は、切り替えを要求せず、確認を外して変化を表示する。
- 画面での切り替えが成功したとき、SigningKeys は、新しい有効な鍵と旧鍵の公開の期限を表示し、Entra のドメインごとの更新のコマンドの再取得と読み戻しの取り込み、実際のサインインの確認、Entra でない信頼先の証明書の更新を案内する。
- 管理者が画面で準備済みの鍵の取り消しを確定したとき、SigningKeys は、その鍵を無効化し、Entra の `NextSigningCertificate` を外す更新のコマンドの再取得を案内する。
- 管理者が共有 XML 鍵の画面を表示したとき、SigningKeys は、旧鍵での新規の署名へ戻す操作を置かず、旧鍵の公開の期限と、その期限までに信頼先へ新しい証明書を登録する復旧の手順を表示する。
- **判断**：画面の確認を保存しないのは、外部の信頼先の登録を IdMagic が確かめられず、時間がたった確認を後の切り替えに使わせないためである。旧鍵へ戻す操作を置かないのは、切り替えの後に旧鍵で新しく署名する API がなく、公開の期限の間は旧鍵の署名だけが検証され続けるからである。
- **例**：EX-SIGNINGKEYS-006-01

### プロセスの再起動

#### REQ-SIGNINGKEYS-007 XML フェデレーション署名資格情報は再起動後も同一である

- PostgreSQL または Vault の提供元の構成では、API のプロセスを再起動したとき、SigningKeys は、再起動の前と同じ有効な証明書とフィンガープリントを返す。
- PostgreSQL に状態を保存する構成では、API のプロセスを再起動したとき、SigningKeys は、準備済みの鍵を保ち、Vault の最新のバージョンを自動で有効にしない。
- **例**：EX-SIGNINGKEYS-007-01

## セキュリティ上の考慮

用途とスコープを分けることで、JWT 用の鍵が XML の Assertion に使われたり、ある SAML のプロファイルが別のプロファイルの資格情報を使ったりすることを防ぐ。
一つの SAML のプロファイルの鍵をローテーションしても、別のプロファイルや JWT の検証用の鍵は変わらない。

公開鍵を配る JWKS とフェデレーションメタデータは認証を要さず、テナントごとのエンドポイントで公開する。
