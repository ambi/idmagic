# アプリケーションのカタログ

## 概要

この文書は、管理者が Application とそのプロトコル設定を作成、参照、更新する仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | Application とプロトコル設定の作成、IdMagic の側の連携の設定の提示、クライアントシークレットの管理、SAML のプロトコル設定の更新、公開するクレームの制限、アイコンの管理 |
| 行為者 | テナント管理者、管理 API のクライアント |
| 扱わないもの | 割り当ては[割り当て](assignment.md)が、サインインポリシーは[サインインポリシー](sign-in-policy.md)が扱う |

## モデル

Application に関連付けるプロトコル設定は最大一つとし、作成時に固定する。
`weblink` のアプリケーションにはプロトコル設定を関連付けず、`federated` と `service` のアプリケーションには、OAuth2 のクライアント、SAML の SP、WS-Federation の RP のいずれか一つだけを関連付ける。
作成の後の再接続、切り離し、プロトコルの種別の変更には対応しない。

プロトコル設定のうち `application_id` を持たないものは、Dynamic Client Registration や信頼の管理 API で作成され、カタログには表示しない正当なレコードである。
すべてのプロトコル設定に Application を必須とはしない。

Application を削除すると、それに紐づくプロトコル設定も連鎖して削除する。
Application に属するプロトコル設定を、各プロトコルの管理 API から直接削除しようとした場合は、競合として拒否する。

- **判断**：一対一の関係をデータベースで保証する理由は、[Application とプロトコル設定の関係を複合外部キーで保証する](../decisions.md#application-とプロトコル設定の関係を複合外部キーで保証する)。

## 操作

### 管理者によるアプリケーションの作成

#### REQ-APPLICATION-007 管理者は管理画面でアプリケーションと 1 つのプロトコルを構成できる

- 管理者が `weblink` のアプリケーションを作成したとき、Application は、プロトコル設定を関連付けずに Application を作り、`ApplicationCreated` を発行する。
- 管理者が `federated` または `service` のアプリケーションを作成したとき、Application は、OAuth2 のクライアント、SAML の SP、WS-Federation の RP のどれか一つと関連付けて Application を作り、`ApplicationCreated` を発行する。
- アプリケーションを作成したとき、Application は、プロトコル設定、クライアントのシークレット、Application、使用量を一緒に確定し、途中で失敗するとどれも残さない。
- 管理者が confidential な OIDC のアプリケーションを作成したとき、Application は、生成した `client_secret` を作成の応答でだけ一度返す。
- 管理者が `client_id_metadata_document` に Client ID Metadata Document の URL を指定して OIDC のアプリケーションを作成したとき、Application は、その URL を `client_id` とし、指定した `scope` をスコープの上限とするクライアントを、リダイレクト URI もシークレットも持たせずに関連付けて作る（REQ-OAUTH2-118）。
- 管理者が `scope` を省いて Client ID Metadata Document の URL のアプリケーションを作成したとき、Application は、ほかの OIDC のアプリケーションと同じデフォルトのスコープを上限にする。
- 管理者がアプリケーションの名前や表示の設定を更新したとき、Application は、`ApplicationUpdated` を発行する。
- 管理者がアプリケーションを削除したとき、Application は、関連付けたプロトコル設定と割り当てを連鎖して削除し、`ApplicationDeleted` を発行する。
- 管理者が User または Group をアプリケーションに割り当てたとき、Application は、`visibility`（`visible` または `hidden`）の割り当てを作り、`ApplicationAssigned` を発行する。
- 管理者が割り当てを解除したとき、Application は、割り当てを消し、`ApplicationUnassigned` を発行する。
- 管理者がアプリケーションを取得または一覧したとき、Application は、呼び出し元のテナントのアプリケーションだけを返す。
- Application は、作成の後にプロトコル設定の再接続、切り離し、種別の変更を受け付けない。
- テナントの `applications` または `oauth2_clients` の上限を超える作成を要求された場合、Application は、422 と `quota_exceeded` で拒否し、Application を作らない。
- テナントに同じ `wtrealm` の WS-Federation の RP か同じ entityID の SAML の SP がある状態で、`wsfed` または `saml` のアプリケーションの作成を要求された場合、Application は、409 と `protocol_already_registered` で拒否し、既存の RP または SP を変えず、Application を作らない。
- テナントに同じ `client_id` のクライアントがある状態で、同じ Client ID Metadata Document の URL のアプリケーションの作成を要求された場合、Application は、409 と `protocol_already_registered` で拒否し、既存のクライアントを変えず、Application を作らない。
- CIMD02-URL-SHAPE を満たさない URL か、`redirect_uris`、`client_type`、`token_endpoint_auth_method`、`jwks_uri`、`tls_client_auth_subject_dn` を伴う Client ID Metadata Document の URL のアプリケーションの作成を要求された場合、Application は、400 と `invalid_request` で拒否し、クライアントも Application も作らない。
- 2,048 文字または 2,048 バイトを超える `wtrealm` か entityID のアプリケーションの作成を要求された場合、Application は、422 と `field_length_exceeded` で拒否し、RP、SP、Application を作らない。
- 別のテナントの主体か存在しない主体の割り当てを要求された場合、Application は、400 と `invalid_request` で拒否し、割り当てを作らない。
- 存在しないか別のテナントのアプリケーションを指定された場合、Application は、存在しない ID と同じ 404 と `application_not_found` で拒否し、名前もプロトコル設定も返さない。
- 不正なアプリケーションの作成または更新を要求された場合、Application は、400 と `invalid_request` で拒否し、Application を変えない。
- **判断**：Client ID Metadata Document の URL のアプリケーションでは、リダイレクト URI、認証方式、鍵を文書が決める。作成の入力で同じ値を受けると、どちらが効くかが分からなくなるので拒否する。
- **判断**：汎用の作成で既存の RP や SP を引き取ると、登録済みの設定を作成の入力で置き換えるため拒否する。Microsoft Entra ID のアプリは、REQ-APPLICATION-019 の専用操作でアプリと Entra ID の連携を同時に作る。
- **例**：EX-APPLICATION-007-01、EX-APPLICATION-007-02、EX-APPLICATION-007-03

#### REQ-APPLICATION-013 admin ロールを持たない利用者は Application を操作できない

- `admin` のロールを持たない利用者がアプリケーション、プロトコル設定、カテゴリ、割り当て、サインインポリシー、テナントのデフォルトのサインインポリシーの管理 API を要求した場合、Application は、403 と `access_denied` で拒否し、どれも変えない。
- **例**：EX-APPLICATION-013-01

### 管理者による Microsoft Entra ID のアプリケーションの登録

#### REQ-APPLICATION-019 Microsoft Entra ID の登録はアプリと Entra ID の連携を同時に作り、割り当てを任意で同時に公開する

- 管理者が Entra のテナント ID を指定して登録したとき、Application は、Microsoft Entra ID の Application、そのアプリのドメインのない Entra ID の連携、指定した割り当てを同じ確定で作り、201 とアプリの ID を返す。
- 管理者が割り当てを省略するか空の配列で登録したとき、Application は、割り当てのないアプリを作る。
- **判断**：登録の時点ではドメインがなく、誰のサインインも変わらないので、割り当てを求めない。割り当てのないアプリのドメインを Entra に適用すると全員が締め出されるので、その危険は適用の手順を示す画面が警告する（REQ-FRONTEND-006）。
- 管理者が登録したとき、Application は、Entra のテナント ID を小文字で保存する。
- Microsoft Entra ID の Application がある間、Application は、既存の割り当て、サインインポリシー、アイコン管理、ポータルの表示規則をそのアプリに適用する。
- 個別ポリシーがない間、Application は、テナントのデフォルトを使う。
- 連携したドメインのない Microsoft Entra ID の Application を削除したとき、Application は、REQ-APPLICATION-018 の関連状態とともに、Entra ID の連携を同じ確定で削除する。
- 同じテナントに同じ Entra のテナント ID の Microsoft Entra ID の Application がある場合、Application は、409 と `entra_tenant_in_use` で登録を拒否する。
- Entra のテナント ID が GUID でない場合、Application は、400 と `invalid_request` で登録を拒否する。
- 割り当てる主体の所属テナント、種別、存在を確かめられない場合、Application は、登録を拒否する。
- 作成が失敗した場合、Application は、アプリ、連携、割り当て、使用量を変えない。
- 連携したドメインがある間、管理者が Microsoft Entra ID の Application を削除した場合、Application は、409 と `entra_relying_party` で拒否し、アプリ、連携、割り当てを変えない。
- 管理者が Microsoft Entra ID の Application を削除したとき、Application は、ドメインの有無を削除と同じ確定の中で連携を固定して判定し、並行して確定したドメインの追加を判定に含める。
- 連携したドメインがある間、管理者がアプリの詳細の画面で削除を選んだとき、Application は、削除を要求せず、先にドメインの解除（Entra の切り戻しの確認を含む）が必要なこと、各ドメインの詳細への入口、編集で状態を無効にすると全員のサインインを止められることを表示する。
- 画面での削除が `entra_relying_party` で拒否されたとき、Application は、同じ案内を表示し、連携したドメインの一覧を取り直す。
- **判断**：ドメインが残る間の削除を、ボタンを隠さずに選ばせて案内するのは、無効なボタンや隠したボタンでは削除の手段と拒否の理由が見えないからである。削除の前の無効化を必須にしないのは、削除の前提が連携の解除で足りるからである。
- 管理者が Microsoft Entra ID の Application のプロトコル設定のうち UsernameToken の照合設定以外をアプリから変更した場合、Application は、409 と `entra_relying_party` で拒否する。
- 管理者が Microsoft Entra ID の Application の UsernameToken の照合設定だけを変更したとき、Application は、WsFederation に設定の検証と保存を求める。
- **判断**：Entra はどのテナントの要求でも同じ realm を送るので、アプリはエンドポイントで区別する。一つの Entra のテナントのドメインは一つのアプリにまとめ、同じテナントに二つのアプリを作らせない。

### 管理者による統合テンプレートからのアプリケーションの作成

#### REQ-APPLICATION-020 管理者は同梱の統合テンプレートのカタログを一覧できる

- 管理者が統合テンプレートのカタログを一覧したとき、Application は、テナントによらない同梱の項目を名前の順に、テンプレートか専用の登録を持つ項目かの種類とともに返す。
- 管理者がテンプレートの項目を一覧したとき、Application は、入力の定義、入力から作る SAML の entityID、ACS URL と起動の URL の雛形、NameID、開示するクレーム、確認日、確認の方法、出典を返す。
- 管理者がアプリケーションの作成を開いたとき、Application は、カタログの項目を一覧し、テンプレートの項目からテンプレートからの作成の画面へ、Microsoft Entra ID の項目から REQ-APPLICATION-019 の登録の画面へ進ませる。
- カタログを読み込めない場合、Application は、作成の画面にその旨を表示し、テンプレートを使わない作成を続けさせる。
- **判断**：Microsoft Entra ID は、予約した realm、Entra のテナント ID の重複の拒否、ドメインの連携を専用の登録だけが扱うので、テンプレートとして汎用の作成へ展開せず、カタログには入口だけを置く。

#### REQ-APPLICATION-021 管理者は統合テンプレートと連携先の値から SAML のアプリケーションを作成できる

- 管理者がテンプレートと入力を指定して作成したとき、Application は、雛形に入力を埋め込んだ entityID、ACS URL と起動の URL、テンプレートの NameID、応答の署名とクレームの開示の規則を持つ SAML の SP と、それに関連付けた Application を作り、`ApplicationCreated` を発行する。
- 管理者が名前を省略するか空白だけにしたとき、Application は、テンプレートの名前をアプリケーションの名前にする。
- テンプレートから作成したアプリケーションを管理者が更新、割り当て、削除するとき、Application は、汎用の作成で作ったものと同じ規則を適用する。
- 存在しないテンプレートか、専用の登録を持つ項目を指定された場合、Application は、400 と `invalid_request` で拒否し、SP も Application も作らない。
- 必須の入力の欠落、テンプレートが宣言しない入力、形式に合わない入力を受けた場合、Application は、400 と `invalid_request` で拒否し、SP も Application も作らない（形式は下の表）。
- テンプレートの規則がクレームの開示の下限（REQ-APPLICATION-006）に反する場合、Application は、400 と `invalid_request` で拒否し、SP も Application も作らない。
- 管理者がテンプレートからの作成の画面を開いたとき、Application は、入力の欄と案内、入力から作る entityID と ACS URL、開示するクレーム、確認日、確認の方法と出典を表示する。
- 確認の方法が公式の文書だけのテンプレートを開いたとき、Application は、実際の連携先で確かめていないことと、作成の後に連携先でサインインを試すことを表示する。
- 画面での作成が成功したとき、Application は、作成したアプリケーションの詳細へ進む。
- **上位の要件**：entityID の重複、長さの上限、クォータの拒否は [REQ-APPLICATION-007](#req-application-007-管理者は管理画面でアプリケーションと-1-つのプロトコルを構成できる) に従う。

| 形式 | 受け付ける値（前後の空白を除いた後） |
| --- | --- |
| `dns_label` | 英数字で始まり英数字で終わる、英数字とハイフンの 1〜63 文字 |
| `https_url` | 2,048 バイト以下の `https` の絶対 URL で、ホストを持ち、利用者情報とフラグメントを持たないもの |

- **判断**：`dns_label` を URL のホストかパスの一部へ埋め込むので、区切りの文字を拒否して、雛形と別のホストやパスを指せないようにする。

### 管理者によるアプリケーションの削除

#### REQ-APPLICATION-018 通常のアプリケーションの削除は、専用の関連状態と使用量を同じ確定で削除する

- 通常のアプリケーションを削除したとき、Application は、Application、プロトコル設定、専用のリフレッシュトークン、クライアントへの同意、クライアント資格情報、クライアントのセッションの関連付け、Agent の資格情報の束縛、割り当て、アイコンと個別のサインインポリシーを同じトランザクションで削除し、204 を返す。
- 通常のアプリケーションを削除したとき、Application は、アプリケーション、OAuth2 クライアントと削除した同意の使用量を、その削除と同じトランザクションで減算する。
- アプリケーションの削除または確定に失敗した場合、Application は、対象とその関連状態と使用量を維持し、削除の成功イベントを発行しない。
- アプリケーションの削除を確定したとき、Application は、`ApplicationDeleted` を一度発行する。
- 通常のアプリケーションを削除したとき、Application は、別のアプリケーションと別のテナントの関連状態を変えない。

#### REQ-APPLICATION-017 組み込みアプリケーションの削除は、関連状態を変えずに拒否される

- `first_party` が真の OAuth2 クライアントに関連付くアプリケーションの削除を要求された場合、Application は、409 と `first_party_client_protected` で拒否し、Application、プロトコル設定、割り当て、サインインポリシーと使用量を変えず、削除のイベントを発行しない。
- 管理者がアプリケーションを一覧または取得したとき、Application は、関連付いた OAuth2 クライアントの `first_party` を `deletion_protected` として返す。
- OAuth2 クライアントに関連付かないアプリケーションを一覧または取得したとき、Application は、`deletion_protected` に偽を返す。
- `deletion_protected` が真のアプリケーションの一覧または詳細を開いたとき、Application は、削除の操作を表示しない。
- **判断**：利用者がサインインする管理コンソールとポータルを、発行済みトークンの有無によらず維持する。

### 管理者によるアプリケーションの参照

#### REQ-APPLICATION-001 管理者はアプリケーション詳細で IdMagic 側の連携設定を確認できる

- 管理者がアプリケーションの詳細を開いたとき、Application は、IdMagic に登録した RP または SP の情報と、接続先に設定する IdMagic の Discovery またはメタデータを分けて表示する。
- 管理者が OIDC のアプリケーションの詳細を開いたとき、Application は、Discovery の URL と `client_id` を表示する。
- 管理者が SAML のアプリケーションの詳細を開いたとき、Application は、IdP のメタデータの URL、entityID、SSO の URL、SLO の URL、署名証明書を表示する。
- Application は、クライアントシークレットを、作成、互換のローテーション、追加の発行に成功した応答の中だけで返す。
- **例**：EX-APPLICATION-001-01

### 管理者によるクライアントシークレットの管理

#### REQ-APPLICATION-002 管理者は通常設定とは独立したセクションでクライアントシークレットを管理できる

- 管理者が有効期限を選んでクライアントシークレットを追加で発行したとき、Application は、新しいシークレットを応答で一度だけ返し、資格情報を作成日、有効期限、`Active` の状態とともに一覧に加える。
- 管理者が互換のローテーションを要求したとき、Application は、新しいシークレットを応答で一度だけ返す。
- 管理者が資格情報を個別に失効させたとき、Application は、その資格情報だけを `Revoked` にする。
- `Active` の資格情報がすでに 2 件ある場合、Application は、追加の発行を 422 と `client_secret_limit_exceeded` で拒否し、資格情報を作らない。
- `Active` の資格情報が 2 件ある間、管理者が編集画面を開いたとき、Application は、追加の発行の操作を無効にし、先に既存の資格情報を失効させるよう案内する。
- 資格情報が `Expired` または `Revoked` の間、管理者が編集画面を開いたとき、Application は、その資格情報の失効の操作を表示しない。
- 管理者が編集画面を開いたとき、Application は、資格情報の一覧、追加の発行、個別の失効を、通常の設定の保存フォームの外の専用のセクションに表示する。
- **例**：EX-APPLICATION-002-01、EX-APPLICATION-002-02、EX-APPLICATION-002-03

### 管理者によるプロトコル設定の更新

#### REQ-APPLICATION-005 管理者は Application の SAML プロトコル設定を更新できる

- 管理者が SAML のアプリケーションの ACS の URL、署名の方針、クレームの規則、IdP プロファイルの割り当てを更新したとき、Application は、同じテナントの SAML の SP の設定だけを更新し、指定した項目の JSON の名前を `changedFields` に持つ `ApplicationUpdated` を発行する。
- 管理者が OIDC または WS-Federation のアプリケーションのプロトコル設定を更新したとき、Application は、関連付けたクライアントまたは RP の設定だけを更新し、指定した項目の JSON の名前を `changedFields` に持つ `ApplicationUpdated` を発行する。
- 管理者が CIMD のアプリケーションの OIDC 設定で `scope` を更新したとき、Application は、スコープの上限を更新する。
- 管理者が CIMD のアプリケーションの OIDC 設定で `scope` 以外の項目を指定した場合、Application は、400 と `invalid_request` で要求を拒否し、設定を変えず、`ApplicationUpdated` を発行しない。
- 管理者が CIMD のアプリケーションの OIDC 設定を編集するとき、Application は、管理画面にスコープの上限の入力欄を表示する。
- 管理者が項目を一つも指定せずにプロトコル設定を更新したとき、Application は、`ApplicationUpdated` を発行しない。
- AuthnRequest の署名を必須にしたのに検証できる証明書がない SAML の設定を指定された場合、Application は、400 と `invalid_request` で拒否し、設定を変えない。
- **例**：EX-APPLICATION-005-01、EX-APPLICATION-005-02

#### REQ-APPLICATION-024 管理者は OIDC アプリケーションの基本情報と OIDC 設定を一度の保存で更新できる

- 管理者が OIDC のアプリケーションの基本情報（名前、状態、起動の URL）と OIDC 設定を一つの要求で更新したとき、Application は、両方を一つの確定で保存し、更新後の詳細とその `ETag` を返す。
- 更新が確定したとき、Application は、変わった基本情報の項目と、指定した OIDC 設定の項目のイベントを、別々の更新と同じ種類で発行する。
- 片方だけを指定したとき、Application は、指定した側だけを変える。
- 基本情報か OIDC 設定のどちらかが検証で拒否された場合、Application は、400 と `invalid_request` で拒否し、両方の保存済みの値を保ち、イベントを発行しない。
- 原因の項目を特定できる検証で拒否する場合、Application は、応答の `fields` に、その項目の要求の中の位置を示す。
- `If-Match` が、アプリケーションの詳細の現在の `ETag` と一致しない場合、Application は、412 と `precondition_failed` で拒否し、両方の保存済みの値を保ち、イベントを発行しない。
- OIDC 以外のアプリケーションを指定された場合、Application は、400 と `invalid_request` で拒否する。
- 管理者が編集画面で保存に失敗したとき、Application は、管理画面に入力を残し、原因の欄または編集の競合を示す。
- 管理者が基本情報や OIDC 設定と一緒にアイコンの変更を保存し、アイコンの変更だけが失敗したとき、Application は、管理画面に、ほかの変更は保存済みであることとアイコンの変更が失敗したことを示す。
- **判断**：対象は、CIMD とサービスを含む、OIDC のクライアントを関連付けたすべてのアプリケーションとする。CIMD で変えられる OIDC 設定は、REQ-APPLICATION-005 と同じく `scope` だけである。
- **判断**：条件付きの更新には、新しいバージョン番号ではなく、詳細の `ETag` を使う。詳細は基本情報と OIDC 設定の両方を含むので、どちらが変わっていても一致しない。

#### REQ-APPLICATION-006 管理者は Application ごとに公開するクレームを制限できる

- 管理者がアプリケーションのクレームの公開の規則を保存したとき、Application は、そのアプリケーションの規則だけを置き換え、`ApplicationClaimMappingUpdated` を発行する。
- 管理者がクレームの公開の規則を保存したとき、Application は、同じテナントのほかのアプリケーションの規則を変えない。
- `Private` の属性かテナントの属性定義にないキーを `source_key` に指定するか、予約したクレーム型を `claim_type` に指定した規則を保存しようとした場合、Application は、400 と `invalid_request` で拒否し、規則を変えない。
- **例**：EX-APPLICATION-006-01、EX-APPLICATION-006-02、EX-APPLICATION-006-03

#### REQ-APPLICATION-023 管理者は OIDC アプリケーションに割当を公開する接続先を選べる

- 管理者が OIDC アプリケーションの設定で `mcp_entitlement_resource_ids` を指定したとき、Application は、同じテナントの登録済みの接続先の ID の一覧を保存し、詳細で返す。
- 存在しない接続先、別テナントの接続先、重複した ID を指定した場合、Application は、400 と `invalid_request` で拒否し、設定を変えない。
- 項目を省略したとき、Application は、設定を保つ。
- 空の配列を指定したとき、Application は、公開を解除する。
- 管理者が OIDC の編集画面を開いたとき、Application は、公開する接続先の選択欄を表示する。
- **上位の要件**：[REQ-OAUTH2-138](../../oauth2/features/token.md)

### 管理者によるアイコンの管理

#### REQ-APPLICATION-008 管理者は Application のアイコンをアップロード・削除できる

- 管理者が 262,144 バイト以下の PNG、JPEG、WebP、GIF の画像をアップロードしたとき、Application は、`icon_object_key` と IdP の配信 URL を指す `icon_url` を保存し、`ApplicationIconUpdated` を発行する。
- 管理者がアイコンを削除したとき、Application は、`icon_object_key` と `icon_url` を空にし、`ApplicationIconUpdated` を発行する。
- アイコンをアップロードまたは削除したとき、Application は、画像と Application からの参照を一緒に確定し、途中で失敗するとどちらも変えない。
- 管理一覧、詳細、利用者のポータルがアイコンを取得したとき、Application は、IdP の配信 URL から画像を返す。
- 画像でないか、262,144 バイトを超えるか、画像のないアップロードを受けた場合、Application は、400 と `invalid_icon` で拒否し、既存のアイコンを置き換えない。
- 別のテナントのアプリケーションの ID でアイコンを取得された場合、Application は、存在しない ID と同じ 404 と `not_found` で拒否し、画像を返さない。
- **例**：EX-APPLICATION-008-01、EX-APPLICATION-008-02、EX-APPLICATION-008-03

### 管理者によるカテゴリの管理

#### REQ-APPLICATION-015 管理者によるカテゴリの作成、更新、削除と割り当ては、名前のあるカテゴリだけを受け付ける

- 管理者がカテゴリを作成、更新、削除したとき、Application は、`ApplicationCategoryCreated`、`ApplicationCategoryUpdated`、`ApplicationCategoryDeleted` を発行する。
- 管理者がカテゴリを削除したとき、Application は、カテゴリと、アプリケーションからそのカテゴリへの参照を一緒に消し、途中で失敗するとどちらも変えない。
- 管理者がアプリケーションにカテゴリを設定したとき、Application は、アプリケーションのカテゴリを指定した集合で置き換え、`ApplicationUpdated` を発行する。
- 名前のないカテゴリの作成または更新を要求された場合、Application は、422 と `category_name_required` で拒否する。
- 存在しないカテゴリをアプリケーションに設定しようとした場合、Application は、422 と `unknown_category` で拒否し、アプリケーションのカテゴリを変えない。
- 存在しないカテゴリの更新または削除を要求された場合、Application は、404 と `category_not_found` で拒否する。

### 管理 API のクライアントによる操作

#### REQ-APPLICATION-004 管理 API クライアントは Application スコープで許可された操作だけを実行できる

- `applications:read` のスコープの API アクセストークンで呼び出されたとき、Application は、アプリケーション、カテゴリ、割り当て、統合テンプレートのカタログの参照だけを許可する。
- `applications:write` のスコープの API アクセストークンで呼び出されたとき、Application は、アプリケーションの作成、プロトコル設定の更新、削除を許可する。
- `settings:read` または `settings:write` のスコープの API アクセストークンで呼び出されたとき、Application は、テナントのデフォルトのサインインポリシーの参照または変更だけを許可する。
- `applications:read` だけのトークンでアプリケーションの変更を要求された場合、Application は、403 と `insufficient_scope` で拒否し、アプリケーションを変えない。
- 別のテナントで発行したトークンを提示された場合、Application は、401 と `invalid_token` で拒否する。
- **例**：EX-APPLICATION-004-01、EX-APPLICATION-004-02、EX-APPLICATION-004-03

## セキュリティ上の考慮

Application、プロトコル設定、カテゴリ、割り当て、サインインポリシーの管理は、いずれも `admin` ロールを持つ、有効かつ認証済みのユーザーに限る。

AuthZEN の action は対象ごとに分かれ、`admin:applications_manage`、`admin:application_assignments_manage`、`admin:application_policies_manage`、`admin:application_categories_manage`、`admin:tenant_default_sign_in_policy_manage` を要求する。

いずれも、操作の対象が呼び出し元と同じテナントに属することを条件とする。

## 実現方式

HTTP とプロトコル設定の管理の編成は ApplicationCatalog が担当する。
Application の状態、更新操作とアクセス判定は Application に残し、各プロトコルからの評価は Catalog を経由しない。

OIDC とサービスクライアントの管理では、Catalog が OAuth2 の公開する `ClientAdministration` と、その入力、結果とエラーを直接利用する。
クォータ、登録の検証、設定とクレームの更新、関連付け、削除とシークレットの管理は OAuth2 が担当する。

Catalog は公開する設定値と資格情報のメタデータへ写す非公開の表示型を持ち、保存型をそのまま JSON へ渡さない。
資格情報の状態も OAuth2 の判定から写し、ハッシュと保存上のクライアント ID を表示へ含めない。

同意などで使う表示名は独立した `ClientNames` の照会で取得し、名前の欠落、空白、読み取りエラーではカタログ名とクライアント ID へ順にフォールバックする。

クライアントをカタログの外で作成した後、[作成の原子性](../data.md#作成の原子性)に従って Application と関連付けを確定し、保存側の関連付けの射影も同期する。
通常設定の更新とクレームの更新は既存どおり別々に確定し、後段が失敗しても前段を取り消す補償を加えない。
削除は[削除の原子性](../data.md#削除の原子性)に従って関連状態と使用量を確定した後にイベントを発行する。
クレームの更新イベントは保存した値と同じ時刻で Application が発行する。

統合テンプレートのカタログは、ApplicationCatalog がバイナリに埋め込む、一項目一ファイルの静的なデータである。
読み込みの時に全項目の形を検査し、失敗すれば起動を止める。

テンプレートからの作成は、入力の形式と、組み立てた ACS URL と起動の URL が https の絶対 URL であることを検査して、汎用の作成と同じ SAML の SP の作成入力を組み立てる。
entityID の長さ、重複と署名の検証は Saml に任せる。
クレームの開示の規則は SP の作成入力に含めて同じ保存で確定するので、規則のない SP が残る間はない。
