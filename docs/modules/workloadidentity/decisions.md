# WorkloadIdentity の設計判断

この文書は、WorkloadIdentity の設計判断を扱う。

| ID | 判断 |
| --- | --- |
| [ADR-WORKLOADIDENTITY-001](#adr-workloadidentity-001) | 外部のアテステーションを検証する RP に徹し長期のシークレットを配らない |
| [ADR-WORKLOADIDENTITY-002](#adr-workloadidentity-002) | 複数の関連付けに一致した主体は優先順位で選ばず拒否する |
| [ADR-WORKLOADIDENTITY-003](#adr-workloadidentity-003) | SPIFFE の規則は信頼設定の種別で選び、トークンの内容で選ばない |
| [ADR-WORKLOADIDENTITY-004](#adr-workloadidentity-004) | SPIFFE バンドルの鍵は取得した文書の形式で選び、Bundle Endpoint は `https_web` だけに対応する |
| [ADR-WORKLOADIDENTITY-005](#adr-workloadidentity-005) | WAG の外部主体を独立した信頼登録で扱う |
| [ADR-WORKLOADIDENTITY-006](#adr-workloadidentity-006) | 検証したワークロードの主体は、監査に常に残し、トークンには信頼設定が許すときだけ載せる |

<a id="adr-workloadidentity-001"></a>

## 外部のアテステーションを検証する RP に徹し長期のシークレットを配らない

### 背景

Agent の実行環境は、Kubernetes、クラウドのインスタンス、SPIFFE の基盤など、すでに自身の資格情報を持っていることが多い。
長期のシークレットを Agent へ配ると、その漏えいが Agent の成りすましに直結する。

### 決定

IdMagic は SPIRE のサーバーやエージェントを同梱、運用せず、外部のアテステーションを検証する RP として動作する。
検証したアテステーションは、Token Exchange の subject と、Agent に束縛したクライアントのアサーション（`spiffe_jwt`、`federated_jwt`）として扱い、長期のシークレットを配布する専用の資格情報の経路は設けない。
信頼するのは事前に登録した発行者だけであり、Trust On First Use は許可しない。

### 検討した代替案

| 案 | 利点 | 採らない理由 |
| --- | --- | --- |
| SPIRE のサーバーを同梱し、IdMagic が SVID を発行する | 実行環境に基盤がなくても、ワークロードを認証できる | 製品が実行環境のアテステーションの基盤を運用することになり、範囲が広がりすぎる。既存の実行環境の資格情報を使えば足りる |
| Agent に長期のクライアントシークレットを配る | 実行環境を問わず使える | シークレットの配布、保管、ローテーションを利用者に負わせ、漏えいが成りすましに直結する |

### 結果と再検討の条件

Agent は、実行環境が発行する短命のトークンだけで、IdMagic のアクセストークンを得る。
その代わり、アテステーションを発行できない実行環境では、この経路を使えない。
X.509-SVID による mTLS など、JWT 以外のアテステーションが要る場合に見直す。

### 関連する要件

- [アテステーションの交換](features/attestation-exchange.md)：REQ-WORKLOADIDENTITY-001、REQ-WORKLOADIDENTITY-002、REQ-WORKLOADIDENTITY-019

<a id="adr-workloadidentity-002"></a>

## 複数の関連付けに一致した主体は優先順位で選ばず拒否する

### 背景

関連付けは主体の glob パターンで書くので、一つの主体が複数の関連付けに一致しうる。

### 決定

同じ主体に複数の有効な `AgentWorkloadBinding` が一致したら、どれかを選ばずに `ambiguous_match` で拒否する。

### 検討した代替案

| 案 | 利点 | 採らない理由 |
| --- | --- | --- |
| より具体的なパターンを優先する規則を置く | 広いパターンと狭いパターンを併用できる | 関連付けを 1 本足しただけで既存のワークロードの対応先が変わりうる。管理者の意図しない成りすまし先の変化を、交換の時点まで検出できない |

### 結果と再検討の条件

関連付けを追加しても、既存のワークロードの対応先は変わらず、重なりは交換の拒否として現れる。

WAG の対応付けでは、一つの主体を値の完全一致で指す個別の対応付けだけを、条件より優先する（[WAG の外部主体を、登録済みの Agent に対応付ける](#adr-workloadidentity-005)）。
条件どうしの重なりは、この判断と同じく拒否する。
個別の対応付けは一つの主体を名指すので、対応先が変わる主体を、管理者が登録の時点で分かる。

その代わり、管理者はパターンが重ならないように関連付けを書く必要がある。
管理画面は主体の例による試行と近似による重なりの警告を返し、重なりを一般的に判定して登録を拒否する規則は設けない。

重なりを登録の時点で検出して拒否できるようになった場合に見直す。

### 関連する要件

- [アテステーションの交換](features/attestation-exchange.md)：REQ-WORKLOADIDENTITY-005

<a id="adr-workloadidentity-003"></a>

## SPIFFE の規則は信頼設定の種別で選び、トークンの内容で選ばない

### 背景

[JWT-SVID 仕様](https://github.com/spiffe/spiffe/blob/main/standards/JWT-SVID.md)は、`sub` が SPIFFE ID であることを求め、`iss` を定めない。
参照実装の go-spiffe は、`sub` のトラストドメインで検証に使うバンドルを選び、`kid` のないトークンを拒否し、`iss` を確かめない。
`kid` は仕様の JOSE ヘッダーの節では任意だが、バンドルの各鍵には `kid` が必須であり、`kid` で鍵を一つに決められる。

一方、Kubernetes の投影 ServiceAccount トークンなど OIDC 互換の JWT の `sub` は SPIFFE ID ではない。
SPIRE は `jwt_issuer` を設定しない限り `iss` を入れないため、`iss` だけで信頼設定を探すと、デフォルトの SPIRE の JWT-SVID を検証できない。

### 決定

信頼設定に検証の種別（`oidc` または `spiffe`）を持たせ、`spiffe` の信頼設定にだけ SPIFFE の規則を掛ける。
種別は登録時に決め、更新では変えない。
`spiffe` の信頼設定の発行者は任意とし、信頼設定は `iss` で探し、なければ `sub` のトラストドメインで探す。
トラストドメインは、テナントの `spiffe` の信頼設定の間で一意にする。

### 検討した代替案

| 案 | 利点 | 採らない理由 |
| --- | --- | --- |
| `sub` が `spiffe://` で始まるときだけ SPIFFE の規則を掛ける | 信頼設定に項目を足さずに済む | トークンの内容で検証の厳しさが変わり、`sub` の形を選べる発行者が規則を外せる |
| `iss` を必須のままにし、SPIRE に `jwt_issuer` の設定を求める（Entra ID と PingFederate の形） | 信頼設定の探し方と一意性の制約を変えずに済む | デフォルトの SPIRE で使えず、SPIRE の OIDC Discovery Provider を外部から到達できる発行者として置く運用が増える。SPIFFE の信頼の単位はトラストドメインであり、`iss` はその代わりにならない。この形の使い方は `oidc` の信頼設定で引き続き使えるため、`spiffe` を足しても失われない |

### 結果と再検討の条件

デフォルトの SPIRE が発行した JWT-SVID を、発行者を登録せずに検証できる。
別のトラストドメインの主体を持つトークンは、`iss` と鍵が一致しても拒否する。
その代わり、管理者は信頼設定の登録時に種別を選び、種別を変えるには登録し直す。
署名の前に読む `sub` を信頼設定の選択に使うため、選択と主体の特定を混同しない実装の規則（[実現方式](features/attestation-exchange.md#実現方式)）を保つ必要がある。
X.509-SVID を受け付ける場合に、種別とトラストドメインの扱いを見直す。

### 関連する要件

- [信頼設定と関連付けの管理](features/trust-configuration.md)：REQ-WORKLOADIDENTITY-008
- [アテステーションの交換](features/attestation-exchange.md)：REQ-WORKLOADIDENTITY-011

<a id="adr-workloadidentity-004"></a>

## SPIFFE バンドルの鍵は取得した文書の形式で選び、Bundle Endpoint は `https_web` だけに対応する

### 背景

[SPIFFE Trust Domain and Bundle](https://github.com/spiffe/spiffe/blob/main/standards/SPIFFE_Trust_Domain_and_Bundle.md) のバンドルは JWKS であり、鍵ごとに `use` が `x509-svid`、`jwt-svid`、`wit-svid` のいずれかである。
`use` がないか未知の値の鍵は無視しなければならない（4.2.2 節）。
`spiffe_refresh_hint` は秒単位の推奨の再取得の間隔で、ないときは 5 分程度を使う（4.1.2、6.1 節）。

[SPIFFE Federation](https://github.com/spiffe/spiffe/blob/main/standards/SPIFFE_Federation.md) は、Bundle Endpoint のクライアントに `https_web` と `https_spiffe` の両方への対応を求める（5.2 節）。

一方、Entra ID は SPIRE の OIDC Discovery Provider の JWKS で JWT-SVID を検証し、鍵に `use: sig` を求める（SPIRE の `set_key_use`）。
この JWKS は SPIFFE バンドルではなく、`jwt-svid` の鍵を含まない。

他製品の扱いは次のとおりである。

| 製品 | 鍵の選別 | 再取得の間隔 | Bundle Endpoint の認証方式 |
| --- | --- | --- | --- |
| Keycloak（SPIFFE IdP） | `jwt-svid` と `use` のない鍵を使い、なければ `sig` の鍵に戻る | ヒントをキャッシュの寿命にし、`kid` の不一致で取得し直す | `https_web` だけ |
| Vault Enterprise（SPIFFE auth） | SPIFFE バンドルとして読む | ヒントを表示する | `https_web` と `https_spiffe` |
| Entra ID、Google Cloud IAM、Okta、PingFederate | SPIFFE バンドルを読まず、汎用の OIDC の JWKS を使う | 汎用の OIDC | — |

### 決定

`spiffe` の信頼設定では、取得した JWKS に `use` が `x509-svid`、`jwt-svid`、`wit-svid` のいずれかの鍵があれば SPIFFE バンドルとして読み、`jwt-svid` の鍵だけを使う。
なければ通常の JWKS として読み、`use` が `sig` か省略の鍵だけを使う。

`jwks_uri` の取得結果は 5 分を上限に再利用し、SPIFFE バンドルの `spiffe_refresh_hint` が短ければ、30 秒を下限としてその秒数まで縮める。
Bundle Endpoint は Web PKI で検証する `https_web` だけに対応する。

### 検討した代替案

| 案 | 利点 | 採らない理由 |
| --- | --- | --- |
| `jwt-svid` の鍵だけを使う | SPIFFE の仕様どおりで、規則が一つで済む | OIDC Discovery Provider の JWKS を登録した `spiffe` の信頼設定が鍵を一つも得られず、Entra ID と同じ構成の SPIRE を、トラストドメインの検証付きで使えなくなる |
| Keycloak と同じく、`use` のない鍵も SPIFFE バンドルから使う | Keycloak と同じ結果になる | 仕様が無視を求める鍵で署名を検証し、取得元の誤りで混ざった鍵を受け付ける |
| `spiffe_refresh_hint` をそのまま再利用の期間にする（Keycloak の形） | 取得元の意図どおりに取得の回数を減らせる | 28 日のようなヒントでは、鍵の入れ替えに遅れる。`kid` の不一致で取得し直す仕組みを持たない |
| `https_spiffe` にも対応する（Vault Enterprise の形） | 仕様の MUST を満たす | 信頼設定にエンドポイントの SPIFFE ID と最初のバンドルを足し、X.509-SVID の検証器を要する。利用者の要求がなく、Keycloak も対応しない |

### 結果と再検討の条件

SPIFFE バンドルの `x509-svid` の鍵で署名したトークンを受け付けない。
OIDC Discovery Provider の JWKS も、`spiffe` の信頼設定でそのまま使える。

SPIFFE バンドルに `use` のない鍵を混ぜた取得元では、その鍵を使えない。
取得元の文書の形式で読み方を選ぶが、取得元は管理者が登録したものであり、ワークロードが提示するトークンでは選べない。

`https_spiffe` の Bundle Endpoint だけを公開する利用者の要求が生じたら、対応を見直す。
`kid` の不一致で取得し直す仕組みを足すなら、ヒントを 5 分より長く使うことを見直す。

### 関連する要件

- [アテステーションの交換](features/attestation-exchange.md)：REQ-WORKLOADIDENTITY-003、REQ-WORKLOADIDENTITY-012
- [信頼設定と関連付けの管理](features/trust-configuration.md)：REQ-WORKLOADIDENTITY-008

<a id="adr-workloadidentity-005"></a>

## WAG の外部主体を、登録済みの Agent に対応付ける

### 背景

WAG では、発行元が個々のワークロードを管理する。
外部の主体を Agent と別に扱うと、所有者、停止、ガードレール、割り当てが二系統になり、外部の基盤で動くエージェントだけ個体ごとに止められない。

### 決定

管理者が登録した Agent に、WAG の発行元と、識別クレームの値の完全一致（個別）か、署名済みクレームの完全一致の組（条件）を対応付ける。
個別を条件より優先し、条件どうしの重なりと、対応先のない主体は拒否する。
個別の対応先が使えないときに、条件へ移らない。
信頼登録と検証の規則は、`WorkloadTrustBundle` と分けたままにする。

トークンは対応先の Agent を表し、個体は不透明な `sub` で見分ける。
発行の根拠（発行元、対応付け、設定バージョン）をトークンに記録し、変更をイントロスペクションで次の照会から反映する。
WAG から発行したトークンには、人の承認とトークン交換を許さない。

### 検討した代替案

| 案 | 利点 | 採らない理由 |
| --- | --- | --- |
| 初回の交換で Agent を自動で作る | 個体ごとの登録が要らない | 所有者を決められず、所有者のいない Agent が増える。発行元の停止状態との同期も要り、停止が追い付かない |
| 外部の主体を Agent と別の種類の主体に保ち、発行ポリシーに割り当てる | 発行元だけで権限を設定できる | 所有者、停止、ガードレールを個体にも集合にも適用できず、エージェントの統制が二系統になる |
| 対応先のない主体だけを発行ポリシーで受け入れる | 登録の前から使える | 対応付けを外した主体が別の経路で通り、停止のつもりの操作が、別の権限での実行になりうる |

### 結果と再検討の条件

Agent の停止、所有者の無効化、ガードレール、割り当てが、外部の基盤で動くエージェントにも効く。
条件でまとめた Agent では、停止と割り当てがまとめた全体に効く。
個別の対応付けを消すと、その個体は条件の側に戻るので、画面で警告する。
基盤の台帳を同期する標準か製品の対応が出たら、個体の登録の方法を見直す。
外部のワークロードが下流へのトークン交換を必要とする要件が生じたときは、交換で渡す主体と上限を検討し直す。

再生記録は、信頼登録の有効性および設定バージョンの確認と同じトランザクションで確定する。
対応付けの変更も設定バージョンを進めるので、判定の後に変わった対応付けでは発行しない。
署名は確定前に行い、確定後にトークンの応答を返す。
この順序によって、署名処理の失敗後に再試行でき、同じ提示が並行した場合に一件だけを受理できる。

### 関連する要件

- [WAG の発行元の信頼とエージェントへの対応付け](features/workload-authorization-grant.md)：REQ-WORKLOADIDENTITY-020、REQ-WORKLOADIDENTITY-021、REQ-WORKLOADIDENTITY-028、REQ-WORKLOADIDENTITY-029
- [WAG によるアクセストークンの発行](../oauth2/features/workload-authorization-grant.md)：REQ-OAUTH2-110、REQ-OAUTH2-111、REQ-OAUTH2-114、REQ-OAUTH2-146
- [リソースアクセスの評価](../oauth2/features/resource-access.md)：REQ-OAUTH2-115

<a id="adr-workloadidentity-006"></a>

## 検証したワークロードの主体は、監査に常に残し、トークンには信頼設定が許すときだけ載せる

### 背景

関連付けはパターンで多くのワークロードを一つの Agent にまとめるので、Agent の識別子だけでは、どのワークロードが要求したかを後から辿れない。
リソースサーバーも、ワークロードごとに扱いを変えられない。

一方、SPIFFE ID や Kubernetes の ServiceAccount の名前は、名前空間やサービスの名前など、内部の構成を含むことが多い。
トークンの宛先には、社外の事業者が運用するリソースサーバーもある。
WIMSE の [Workload Identifier](https://datatracker.ietf.org/doc/draft-ietf-wimse-identifier/) の草案も、外から見える識別子に内部の命名を出さないよう求める。

AWS と Google Cloud は、外部の主体を監査ログに残す。
Entra ID のアクセストークンのクレームの一覧には、外部の主体を載せるものがない。

### 決定

監査イベントには、信頼設定の選択によらず、署名を検証した主体を載せる。

アクセストークンとイントロスペクションには、信頼設定の `include_subject_in_tokens` が `true` のときだけ、`workload` のクレームで `sub` と `iss` を載せる。
デフォルトは `false` とする。
`iss` は、登録した発行者との一致を確かめた場合だけ載せる。

### 検討した代替案

| 案 | 利点 | 採らない理由 |
| --- | --- | --- |
| 常にトークンに載せる | 設定が要らない | 内部の構成が社外のリソースサーバーにも渡り、管理者が止められない |
| RFC 8693 の `act` に入れる | 登録済みのクレームを使える | `act` は現在の行為者の連鎖であり、トークンの主体を得たワークロードという意味と食い違う |
| [Transaction Tokens](https://datatracker.ietf.org/doc/draft-ietf-oauth-transaction-tokens/) の草案の `req_wl` に合わせる | 草案と名前がそろう | 値が文字列一つなので、発行者ごとに意味が変わる OIDC の `sub` を、発行者と組にして表せない |
| `trust_domain` も載せる | リソースサーバーが SPIFFE ID を解析せずに済む | SPIFFE ID と重複する。`oidc` の信頼設定のトラストドメインは管理者が付けるラベルで、検証した値ではない |

### 結果と再検討の条件

どのワークロードが交換し、認証し、拒否されたかを、監査だけで辿れる。
リソースサーバーに主体を渡すには、管理者が信頼設定ごとに有効にする必要がある。

設定は信頼設定に付くので、同じ信頼設定のワークロードについて、宛先ごとに載せるかを変えられない。
設定を `false` に戻しても、発行済みのトークンとその交換で得たトークンは、有効期限までクレームを保つ。

宛先ごとに選ぶ要求が生じるか、アクセストークンでワークロードを表す標準のクレームが定まったら見直す。

### 関連する要件

- [アテステーションの交換](features/attestation-exchange.md)：REQ-WORKLOADIDENTITY-001、REQ-WORKLOADIDENTITY-017、REQ-WORKLOADIDENTITY-019
- [信頼設定と関連付けの管理](features/trust-configuration.md)：REQ-WORKLOADIDENTITY-008
- [トークン](../oauth2/features/token.md)：REQ-OAUTH2-148
