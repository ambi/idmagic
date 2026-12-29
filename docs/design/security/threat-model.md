# 脅威モデル

プロダクトが何から守られているかを、脅威の側から書く。ほかの一次情報文書はプロダクトが何をするかを書くので、実装された制御が正しく働いているかは照合できる。しかし**応えるべき制御がそもそも無い**とき、その欠落はどの記述とも矛盾しないので見過ごされる。この文書はその一段上を引き受ける。

[仕様フォーマット](../../formats/specification-format.md)は「拒否が書かれていない制御には、照合すべき記述がない」と述べる。同じ形が一段上にも当てはまる。**脅威が書かれていなければ、制御の欠落は何の記述とも矛盾しない。** `mise run check-rule -- security-controls` は宣言された拒否がテストされていることを確かめるが、宣言そのものが無い制御については何も言わない。

**この一覧は網羅ではない。** 現時点で識別した脅威であり、書かれていないことは検討して問題なしと判断したことを意味しない。網羅を主張しないことと、見直しの契機を定めておくことが、この文書が静的な保証と誤読されないための条件である。

**攻撃の手順は書かない。** 各行が述べるのは何が起こりうるかであって、どうやるかではない。再現手順、具体的なパラメーター、未対応の経路の詳細はここに置かない。

## 読み方

分類は STRIDE を用いる。脅威の見落としを防ぐ網としては十分に粗く、このプロダクトの関心を素直に覆うからである。攻撃木と攻撃ライブラリは、網羅性の主張が弱く維持の費用が高いので採らない。`Category` 列の値は次の 6 つに限る。

| 分類 | 意味 |
|---|---|
| `Spoofing` | 別の主体になりすます |
| `Tampering` | 内容または状態を改竄する |
| `Repudiation` | 行った操作を後から否認できてしまう |
| `Information disclosure` | 見えてはならないものが見える |
| `Denial of service` | 正規の利用を妨げる |
| `Elevation of privilege` | 与えられていない権限を得る |

LINDDUN は併用しない。7 分類のうちこのプロダクトで意味を持つ Identifying と Data disclosure は STRIDE の情報漏洩と重なり、Non-compliance は [全体の標準仕様](../../requirements/standards.md) の GDPR 3 行で既に扱っている。残る Linking、Detecting、Unawareness を脅威として立てると、主体を識別し関連付けるという IdP の職務そのものを脅威と呼ぶことになる。Non-repudiation は符号が逆で、LINDDUN では否認できないことが脅威、STRIDE では否認できることが脅威であり、監査を保証するプロダクトとしては後者を採る。個人データの観点は情報漏洩の下位として扱い、該当する行を GDPR の規範 ID へ結びつける。**再検討の条件**は、同意管理または目的制限をテナント向けの機能として提供したときである。

`THREAT-NNN` は不変であり、一度参照されたら変更しない。境界や分類を ID に埋めないのは、再分類のたびに ID が嘘になるからである。分類は列で持てば、再分類は列の変更で済む。脅威が当てはまらなくなったときは行を削除せず、`Threat` 列の末尾に後継の ID または当てはまらなくなった理由を書き、`Status` を `retired` にする。ID を消すと、その脅威を検討したという事実まで消える。

`Controls` が指すのは次の 4 つに限る。`REQ-<MODULE>-NNN` は規範シナリオ、大文字の識別子は [全体の標準仕様](../../requirements/standards.md) または各モジュールの `standards.md` の規範、`[文書の題名：節](相対パス#アンカー)` はその文書の節、`[文書の題名](相対パス)` は節に切り出せない文書全体の判断である。文書はパスの文字列ではなくリンクで指す。リンクにすれば `mise run check-rule -- links` が参照先の実在を確かめ、読み手は題名から参照先の内容を知れる。応える規範が 1 つも無い行は `—` とする。**制御の側に新しい ID 体系を作らず、計画中のものも指さない。** ここは現在存在する保護だけを並べる列であり、これから作るものを混ぜると、読み手は表を見て何が守られているかを判断できなくなる。

`runbooks/` を指す行は必ず `planned` になる。運用手順書は事象の最中に読む手順であってプロダクトが従う規範ではないので、対応するテストを持たず、検査の対象にもならない。手順としての保護が実在することと、それが規範として書かれていることは別である。

`Status` は 4 値である。

| 状態 | 意味 |
|---|---|
| `covered` | 応える制御があり、規範 ID または一次情報文書の規則として名指しできる |
| `planned` | 応える制御が無いか、あっても規範として書かれていない |
| `accepted` | 制御を設けないことを意図して選んだ。理由と再検討の条件を [Accepted residual risk](#受容した残留リスク) に書く |
| `retired` | この脅威はもう当てはまらない。行は残し、`Threat` 列に後継または理由を書く |

**`planned` は「何も無い」と「あるが規範化されていない」の両方を含む。** どちらであるかは `Controls` を見れば分かる。`—` の行には応える保護が無く、識別子が並ぶ行には規範として書かれていない部分的な保護がある。この区別を落とすと、運用手順書の指示やゲートウェイへの要求として実在する保護が、表の上では存在しないものとして読まれる。

**是正を担う issue はこの表に書かない。** 対応する issue の側で `THREAT-NNN` を名指しする。向きを一方向に保つのは、一次情報文書が現在の状態を書く場所であり、まだ存在しない制御への前方参照を書くと、issue が閉じた時点で参照が黙って腐るからである。どの issue がある脅威を担っているかは `gh issue list --search THREAT-NNN` で引ける。

`planned` と `accepted` の行こそがこの文書の主な出力である。だから負債を別ファイルへ切り出さない。切り出すと、一覧を読んだ人が欠落に気づかずに読み終えてしまう。

## 状態ごとに求める証拠

脅威に応える制御が実際に働いていることは、行の状態ごとに次の証拠で判断する。
扱うのはリポジトリ内で作れる証拠であり、外部のセキュリティレビューと侵入試験は含めない。
証拠が示すのは、識別した脅威に応える制御が働いていることまでであり、識別していない脅威については何も示さない。

| 状態 | 求める証拠 | 実行 |
| --- | --- | --- |
| `covered` | `Controls` 列が指す規範 ID を名指すテスト | `mise run test-go`、`mise run test-ui-e2e` |
| `planned` | テストではなく、その欠落を担う開いた issue があること | `gh issue list --search THREAT-NNN` |
| `accepted` | 受容の理由と再検討の条件が[受容した残留リスク](#受容した残留リスク)に書かれていること | `mise run check-rule -- links` が見出しの実在を確かめる |
| `retired` | 追加の証拠を求めない | 実行しない |

`planned` の行にテストを求めないのは、テストが照合すべき規範がまだないからである。
規範を書いた時点でその行は `covered` へ移り、テストを求められる。

### 制御の種類ごとの検証手段

| 制御の種類 | 検証手段 | 実行 | 合否条件 | 実行環境 |
| --- | --- | --- | --- | --- |
| 認証、認可、テナント境界で許可しない操作 | 受け入れテスト | `mise run test-go` | エラーを返すだけでなく、状態の変更、トークンの発行、外部への通知のいずれも残らない（[テスト方針](../../development/testing.md#レスポンスだけでは副作用を証明できない場合)） | リポジトリ内 |
| 許可しないと宣言した制御の被覆 | 静的検査 | `mise run check-rule -- security-controls`、`mise run report-security-test-gaps` | 許可しないと宣言する制御にテストがあり、拒めないガードがない | リポジトリ内 |
| 信頼境界での値の解析、分割、正規化、比較 | プロパティテスト、ファジング | `mise run test-go-fuzz-all` | 仕様から導いた不変条件、往復、受け付けなかったあとに何も変わらないことが破れない。対象と判定は各モジュールの `security.md` が定める | リポジトリ内 |
| レスポンスヘッダー、Cookie の属性、同一オリジンの前提 | E2E | `mise run test-ui-e2e` | ブラウザーが実際に受け取る値が規範のとおりである | リポジトリ内 |
| 鍵素材の秘匿と失効 | 単体、アダプター統合 | `mise run test-go` | 鍵素材が API、ログ、設定リファレンスへ出ず、失効後の暗号文を復号できない | リポジトリ内 |
| 依存の既知の脆弱性 | 依存監査と Go の到達性解析 | `mise run audit-dependencies`、`mise run check-rule -- vulnerability-suppressions` | 未処理の既知の脆弱性と、理由または期限を欠く抑制がない | リポジトリ内 |
| リポジトリへ混入したシークレット | 走査 | `mise run lint-repo`、`mise run audit-secrets-history` | 作業ツリーと Git の履歴のどちらにも検出がない | リポジトリ内 |
| 危険な実装のパターン | 静的解析 | 定期実行の CodeQL | 新たな警告がない | リポジトリ内 |
| 取り込んだ依存物と配布する成果物の来歴 | 供給鎖の検証 | 定めていない | 来歴を確かめられ、差し替えを識別できる | 手段が未定 |

## 信頼境界

境界は、そこで**何を信用しないか**とともに書く。信用しないものが書かれていない境界は線でしかなく、越えるときに何を検査すべきかを言えない。

| 境界 | ここで信用しないもの |
|---|---|
| ブラウザーとゲートウェイ | リクエストの出所。セッション Cookie の存在は、そのリクエストがプロダクト自身の UI から出たことを証明しない |
| ゲートウェイと API プロセス | 受信ヘッダー。`X-Request-ID` と転送系ヘッダーはクライアントが制御できる |
| テナント境界 | URL、本文、クエリ文字列で与えられた `tenant_id` と `sub`。別テナントで発行されたページングのカーソル |
| 主体と権限 | ロールを持つことだけ。UI での非表示。権限が下流の呼び出しへ自動的に伝播すること |
| 資格情報と認証 | 呼び出し元が本人であるという主張。第二要素を省略できるという端末側の記憶 |
| プロトコルとトークン | 提示されたトークンが提示者のものであること。リダイレクト先。クライアントが送るメタデータ URL |
| 鍵と可逆なシークレット | マスターキー提供元への到達性。暗号文が置かれていた場所 |
| 単一ホストとクラウドの管理面 | VM の短命トークンと CI の OIDC の主体。CI は main の push とリポジトリの不変な ID を照合し、VM はレジストリの読み取りと専用バックアップバケットへの新規作成に限定する。鍵を含むバックアップの読み取りは運用者だけが行う。初回管理者の登録は [Seeding の権限境界](../../modules/seeding/features/seed-run.md#セキュリティ上の考慮)に従う |
| 上流の外部権威 | 外部 IdP、SCIM の取り込み元、アテステーション発行者が主張する属性と主体 |
| 下流の外部受信者 | 配信先が正しいこと。受信側が署名を検証すること |
| MCP Gateway と外部サービスの上流 | 登録 URL の DNS の応答、リダイレクト、応答の量と所要時間。呼び出し元が送った資格情報と本人の識別情報 |
| MCP Gateway の REST 上流 | 配置先の運用者が選んだ固定の HTTPS 宛先。閉域の宛先も許すため、到達範囲は運用者が管理する。呼び出し元の引数では操作と宛先を増やさず、上流のヘッダーとリダイレクトをクライアントへ渡さない |
| 管理の構成の MCP Gateway | テナントの管理者が登録した上流の URL と DNS の応答。経路のテナントと、セッション、トークンの発行者、宛先の一致。同じオリジンを共有するほかのテナントの画面 |
| 公開された MCP サーバーからの取得 | 登録 URL の DNS の応答、リダイレクト、応答の量と所要時間。PRM が宣言する認可サーバーとスコープ、`tools/list` の名前と説明。MCP サーバーへ渡した一覧取得用のトークンの使われ方 |
| SSF の受信側のクライアント | 指定した配送先と `events_requested`。発行済みのトークンが今の許可を表すこと。自身のストリームだけを操作すること |
| 永続化と非同期実行 | ジョブの `params` と `result` の中身。ハンドラーが 1 回だけ動くこと |
| 運用者と制御面 | 実行環境を取れる者。起動時設定の値 |
| IdMagic と Directory Connector | 公開鍵を持つことだけでは要求元を証明しない。設定した IdMagic への TLS 接続と署名 JWT、tenant、Connector、要求 ID、鍵と設定の世代、期限の束縛を検査する |

## 資産

| 資産 | 喪失時の影響 | 一次情報 |
|---|---|---|
| パスワード、TOTP シード、WebAuthn 資格情報、復旧コード | 任意のユーザーへのなりすまし | Authentication、可逆なものは DataKeys の DEK で保護 |
| 署名鍵 | 任意のトークン、アサーション、SET の偽造 | SigningKeys |
| DEK とマスターキー | 可逆なシークレット全体の復号 | DataKeys、マスターキーは OpenBao または鍵セットのファイル |
| ログインセッション | 本人としての操作の継続 | `authentication_sessions` |
| 認可コード、`request_uri`、デバイスコード、リフレッシュトークン | 認可の横取りと権限の継続的な取得 | OAuth2 |
| API アクセストークン | テナント運用または本人のアカウント権限での機械アクセス | ApiTokens |
| 個人データ（User 属性、CSV の入力、監査イベントの PII） | 法的義務の違反と当事者への直接の害 | IdManagement（CSV の保持と削除は REQ-IDMANAGEMENT-080）、Audit |
| 直前のサインインの位置（IP から推定し、0.1 度に丸めた一件） | 利用者の所在の推測 | Authentication（保存と消去は REQ-AUTHENTICATION-057） |
| 監査記録 | 何が起きたかを後から言えなくなる | Audit |
| テナントの信頼設定（外部 IdP、RP、SP、`WorkloadTrustBundle`） | サインイン経路の乗っ取り | Tenancy、Authentication、Saml、WsFederation、WorkloadIdentity |
| 接続先の利用割当 | AI エージェントが使える接続先と段階の書き換え | AccessControl |
| 起動時設定 | 全体の構成の掌握 | 共通の起動処理 |

## ブラウザーと gateway

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-001 | Spoofing | 攻撃者のサイトが利用者のセッション Cookie に便乗して状態変更操作を呼ぶ | System, Authentication | [認可設計：その他の境界の規則](authorization.md#その他の境界の規則)、REQ-AUTHENTICATION-005 | `covered` |
| THREAT-002 | Tampering | ログイン、同意、ポータルの画面を埋め込み、利用者の操作を別の意味に変える | System | [API ガイドライン：セキュリティレスポンスヘッダー](../application/api-guidelines.md#セキュリティレスポンスヘッダー) | `covered` |
| THREAT-003 | Information disclosure | 注入したスクリプトがセッションとトークンを持ち出す | System | [API ガイドライン：セキュリティレスポンスヘッダー](../application/api-guidelines.md#セキュリティレスポンスヘッダー) | `covered` |
| THREAT-004 | Information disclosure | 単一ページアプリがブラウザーに保持するアクセストークンが、スクリプト実行の成立時にそのまま持ち出される | System | [Frontend の設計判断：管理コンソールとアカウントポータルを BFF ではなく SPA の OIDC RP にする](../../modules/frontend/decisions.md#管理コンソールとアカウントポータルを-bff-ではなく-spa-の-oidc-rp-にする) | `accepted` |
| THREAT-005 | Information disclosure | 認可コードやトークンを含む URL が Referer で外部へ渡る | System, OAuth2 | [API ガイドライン：セキュリティレスポンスヘッダー](../application/api-guidelines.md#セキュリティレスポンスヘッダー) | `covered` |
| THREAT-006 | Elevation of privilege | アカウントポータルのトークンで管理 API へ到達する | System, ApiTokens | [認可設計：スコープの語彙](authorization.md#スコープの語彙)、REQ-APITOKENS-004 | `covered` |
| THREAT-007 | Denial of service | 低速な接続と過大な本体で接続枠とメモリを枯渇させる | System | [スケーリング・負荷設計：接続と本体の上限](../performance/scaling.md#接続と本体の上限) | `covered` |
| THREAT-008 | Spoofing | ログイン画面を模した別のサイトが資格情報を受け取る | Authentication | WEBAUTHN3-AUTHENTICATION | `accepted` |

## Gateway と API プロセス

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-009 | Repudiation | クライアントが `X-Request-ID` を偽装し、相関を壊して追跡を妨げる | System | [オブザーバビリティ設計：シグナル間の相関](../observability/README.md#シグナル間の相関) | `covered` |
| THREAT-010 | Tampering | 受信ヘッダーの制御文字がログとレスポンスヘッダーへ注入される | System | [オブザーバビリティ設計：シグナル間の相関](../observability/README.md#シグナル間の相関) | `covered` |
| THREAT-011 | Information disclosure | 平文への降格により、Cookie とトークンが経路上で読まれる | System | [API ガイドライン：セキュリティレスポンスヘッダー](../application/api-guidelines.md#セキュリティレスポンスヘッダー) | `accepted` |
| THREAT-012 | Spoofing | 同一オリジンでない構成でデプロイされ、Cookie のスコープと `Origin` 検証の前提が崩れる | System | [ランタイムアーキテクチャ：実行単位](../architecture/runtime.md#実行単位) | `planned` |
| THREAT-100 | Spoofing | クライアントが転送ヘッダーを偽装し、IP 単位の抑制と CIDR 条件を回避する | System | REQ-SYSTEM-032 | `covered` |

## テナント境界

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-013 | Elevation of privilege | リクエストに含めた `tenant_id` や `sub` を信じさせ、別テナントを操作する | Tenancy | [認可設計：テナント境界](authorization.md#テナント境界)、REQ-TENANCY-009 | `covered` |
| THREAT-014 | Information disclosure | 未知のサブドメインがデフォルトテナントへ落ち、デフォルトテナントの情報が見える | Tenancy | REQ-TENANCY-008 | `covered` |
| THREAT-015 | Information disclosure | 正規ロケーション以外の経路からテナントへ到達する | Tenancy | REQ-TENANCY-009、REQ-TENANCY-010 | `covered` |
| THREAT-016 | Information disclosure | 別テナントで発行されたページングのカーソルを再利用する | Tenancy, Audit | [認可設計：テナント境界](authorization.md#テナント境界)、REQ-AUDIT-004 | `covered` |
| THREAT-017 | Information disclosure | 権限のない対象と存在しない対象のレスポンス差から、他テナントの資源の存在を推測する | Tenancy, AccessControl | [認可設計：その他の境界の規則](authorization.md#その他の境界の規則) | `covered` |
| THREAT-018 | Elevation of privilege | 他テナントの関係タプルが細粒度認可の判定に寄与する | AccessControl | REQ-AUTHORIZATION-006 | `covered` |
| THREAT-122 | Elevation of privilege | 関係の書き込みで Group の成員のタプルを作るか、Agent を Group の成員に見せかけ、所属していない Group への MCP の操作割当で実行する | AccessControl | REQ-AUTHORIZATION-016、REQ-IDMANAGEMENT-117: 成員は IdManagement の現在の所属だけで判定し、Agent は同じ種別のエージェントの Group でだけ成員にする。人の Group への割当を Agent の根拠にしない | `covered` |
| THREAT-019 | Elevation of privilege | 非同期の実行が処理の途中で別テナントの範囲へ到達する | Jobs | REQ-JOBS-006、[認可設計：テナント境界](authorization.md#テナント境界) | `covered` |
| THREAT-020 | Spoofing | 他テナントの署名鍵で発行したトークンが受理される | SigningKeys, OAuth2 | REQ-SIGNINGKEYS-004、REQ-OAUTH2-034 | `covered` |
| THREAT-021 | Elevation of privilege | 他テナントのワークロード信頼設定を使って資格情報を得る | WorkloadIdentity | REQ-WORKLOADIDENTITY-007、REQ-WORKLOADIDENTITY-009 | `covered` |
| THREAT-022 | Denial of service | 単一テナントの投入がレーンを占め、他テナントの非同期処理が滞る | Jobs, Tenancy | REQ-JOBS-009 | `planned` |
| THREAT-023 | Information disclosure | 管理者が別テナントの監査記録を検索し、別所有者や別範囲の監査成果物を取得できる | Audit | REQ-AUDIT-001、REQ-AUDIT-011、[認可設計：テナント境界](authorization.md#テナント境界)。成果物の各操作で現在の権限、所有者、範囲を照合し、成功状態と期限を検査する | `covered` |

## 主体と権限

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-024 | Elevation of privilege | 新設した管理 API がスコープ宣言を持たず、あらゆるスコープから到達できる | ApiTokens | [認可設計：対話セッション限定の操作](authorization.md#対話セッション限定の操作)、REQ-APITOKENS-004 | `covered` |
| THREAT-025 | Elevation of privilege | トークン発行の操作を通じて、任意のスコープ集合を持つ資格情報を作る | ApiTokens, OAuth2 | [認可設計：対話セッション限定の操作](authorization.md#対話セッション限定の操作)、REQ-AUTHENTICATION-004、REQ-APITOKENS-005 | `covered` |
| THREAT-026 | Elevation of privilege | 外部 IdP の登録を通じて、任意のユーザーとしてサインインする経路を作る | Authentication | REQ-AUTHENTICATION-025 | `covered` |
| THREAT-027 | Elevation of privilege | 代行または委譲が、元の主体の権限を超える | OAuth2, AccessControl | RFC8693-DELEGATION-DEFAULT、RFC8693-DELEGATION-DEPTH、REQ-OAUTH2-048、REQ-TENANCY-021、REQ-AUTHORIZATION-004、REQ-AUTHORIZATION-016、REQ-OAUTH2-083、REQ-OAUTH2-079、REQ-OAUTH2-143。ゲートウェイの上流の宛先への交換は、元のトークンのスコープを超えて宛先のスコープを発行する例外であり、管理者が登録した宛先と、評価が許可した呼び出しごとの一回限りの許可に限り、委任は元のトークンのスコープで確かめ、`offline_access` と更新トークンを出さない | `covered` |
| THREAT-028 | Repudiation | 代行による操作を本人の操作と区別できず、誰が行ったかを争える | Audit, OAuth2 | REQ-AUDIT-005、REQ-AUDIT-006、REQ-OAUTH2-049 | `covered` |
| THREAT-029 | Spoofing | 無効化または削除した主体のセッションとトークンが生き残る | IdManagement, Authentication, OAuth2 | REQ-PLATFORM-001、REQ-PLATFORM-002、REQ-AUTHENTICATION-009、REQ-OAUTH2-046、REQ-OAUTH2-012 | `covered` |
| THREAT-030 | Elevation of privilege | 通常のテナント管理者が制御面の操作へ到達する | Tenancy, SigningKeys | REQ-TENANCY-014、REQ-SIGNINGKEYS-009、REQ-DATAKEYS-006 | `covered` |
| THREAT-031 | Elevation of privilege | 判定に必要な事実が得られない状況が、許可として扱われる | AccessControl | REQ-AUTHORIZATION-005、REQ-AUTHORIZATION-016、AUTHZEN-FGA-FAIL-CLOSED、[認可設計：その他の境界の規則](authorization.md#その他の境界の規則) | `covered` |
| THREAT-032 | Information disclosure | 列挙が打ち切りを隠し、権限のない対象の存在を推測させる | AccessControl | REQ-AUTHORIZATION-007 | `covered` |

## 資格情報と認証

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-033 | Spoofing | 資格情報の総当たりでアカウントへ到達する | Authentication | REQ-AUTHENTICATION-008、REQ-AUTHENTICATION-060、[可用性設計：共有状態](../reliability/availability.md#共有状態) | `covered` |
| THREAT-034 | Spoofing | 他所で漏洩したパスワードの使い回しでアカウントへ到達する | Authentication | NIST63B4-PASSWORD-MINIMUM、[パスワード：セキュリティ上の考慮](../../modules/authentication/features/password.md#セキュリティ上の考慮) | `accepted` |
| THREAT-035 | Information disclosure | データベースの流出からパスワードが復元される | Authentication | NIST63B4-PASSWORD-STORAGE | `covered` |
| THREAT-153 | Spoofing | 入力中または入力済みの TOTP のコードを盗み、有効な間に使う | Authentication | REQ-AUTHENTICATION-059、[TOTP](../../modules/authentication/features/totp.md) | `accepted` |
| THREAT-154 | Spoofing | 同じ親ドメインの別のホストから Cookie を書き込み、利用者を攻撃者のセッションで操作させる | Authentication, Tenancy | REQ-TENANCY-006、REQ-TENANCY-007、[セッション：セキュリティ](../../modules/authentication/features/session.md#セキュリティ) | `accepted` |
| THREAT-155 | Spoofing | 盗んだか推測したセッションの Cookie を、期限か失効まで使う | Authentication | [セッション：期限と同時セッション](../../modules/authentication/features/session.md#期限と同時セッション)、REQ-AUTHENTICATION-013 | `accepted` |
| THREAT-159 | Spoofing | 第二要素を求めないテナントで、盗んだパスワードだけを使ってサインインする | Authentication, SignInPolicy | [サインインポリシー](../../modules/application/features/sign-in-policy.md)、REQ-AUTHENTICATION-007、REQ-SYSTEM-033 | `accepted` |
| THREAT-160 | Spoofing | 初期パスワードを決めた管理者が、その値で利用者になりすましてサインインする | IdManagement, Authentication | REQ-IDMANAGEMENT-042、REQ-IDMANAGEMENT-047 | `accepted` |
| THREAT-036 | Spoofing | 端末の記憶を悪用して第二要素を省略する | Authentication | REQ-AUTHENTICATION-027、REQ-AUTHENTICATION-028、REQ-AUTHENTICATION-029 | `covered` |
| THREAT-037 | Spoofing | パスワード再設定の導線を使ってアカウントを乗っ取る | Authentication | REQ-AUTHENTICATION-016、REQ-AUTHENTICATION-008 | `covered` |
| THREAT-038 | Information disclosure | 認証と復旧のレスポンス差から、利用者名の存在を暴く | Authentication | REQ-AUTHENTICATION-016、[パスワード：セキュリティ上の考慮](../../modules/authentication/features/password.md#セキュリティ上の考慮) | `covered` |
| THREAT-039 | Spoofing | 外部 IdP が主張するメールアドレスを信じ、既存アカウントへ結び付ける | Authentication | REQ-AUTHENTICATION-001、REQ-AUTHENTICATION-002 | `covered` |
| THREAT-040 | Repudiation | 資格情報の変更が本人に知られないまま行われる | Authentication | REQ-AUTHENTICATION-030、REQ-AUTHENTICATION-031、REQ-AUTHENTICATION-032、REQ-AUTHENTICATION-033 | `covered` |
| THREAT-041 | Spoofing | 承認リクエストを繰り返し送り、利用者が誤って承認する | OAuth2 | CIBA-CORE-BINDING-MESSAGE、REQ-OAUTH2-043、REQ-OAUTH2-040 | `covered` |
| THREAT-112 | Spoofing | MCP クライアントへ渡った承認の URL を別人に開かせ、その人の判断で自分の操作を承認させる | OAuth2, McpGateway | REQ-OAUTH2-043、REQ-OAUTH2-093: URL は UUID だけを含み、本人宛ての承認リクエストだけを本人のセッションで判断させる | `covered` |
| THREAT-083 | Spoofing | 盗んだ Kerberos 応答を別の接続やレプリカで再送し、メールの一致や AD の名前の再利用で別 User へ結び付ける | Authentication, Sourcing | REQ-AUTHENTICATION-042、REQ-SOURCING-016: SPN、realm、CBT、期限、共有の再送拒否、明示的な対応または検証済み PAC の利用者 SID と指定した Connector の対応 | `covered` |

## プロトコルとトークン

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-042 | Tampering | 横取りした認可コードを交換する、または二重に交換する | OAuth2 | RFC7636-S256、RFC7636-VERIFY、RFC9700-AUTHORIZATION-CODE、REQ-OAUTH2-015 | `covered` |
| THREAT-043 | Tampering | 緩いリダイレクト先の照合により、認可の結果が別の宛先へ渡る | OAuth2 | RFC9700-REDIRECT-MATCH、RFC7591-REDIRECT-URI、REQ-OAUTH2-023 | `covered` |
| THREAT-044 | Spoofing | どの発行者からのレスポンスかを区別できず、別の発行者のレスポンスを受け入れる | OAuth2 | RFC9207-ISS | `covered` |
| THREAT-045 | Tampering | 使用済みのリフレッシュトークンを再生する | OAuth2 | RFC9700-REFRESH-REPLAY、REQ-OAUTH2-006、REQ-OAUTH2-018 | `covered` |
| THREAT-046 | Spoofing | 持ち出したアクセストークンを、発行時とは別の提示者が使う | OAuth2 | RFC9449-TOKEN-BINDING、RFC9449-ATH、RFC8705-CERT-BOUND、REQ-OAUTH2-029、REQ-OAUTH2-045 | `covered` |
| THREAT-047 | Tampering | PAR の `request_uri` を再利用する | OAuth2 | RFC9126-SINGLE-USE、REQ-OAUTH2-009 | `covered` |
| THREAT-048 | Spoofing | クライアントアサーションを改竄または再生してクライアントになりすます | OAuth2 | RFC7523-CLIENT-ASSERTION、REQ-OAUTH2-028、REQ-OAUTH2-007 | `covered` |
| THREAT-049 | Information disclosure | クライアント認証の失敗理由の差から、登録済みクライアントの存在を見分ける | OAuth2 | REQ-OAUTH2-007 | `covered` |
| THREAT-050 | Information disclosure | クライアントメタデータの取得を通じて、内部ネットワークへ到達させる | OAuth2 | REQ-OAUTH2-017、REQ-OAUTH2-118、CIMD02-URL-SHAPE、CIMD02-FETCH | `covered` |
| THREAT-051 | Denial of service | プロトコルエンドポイントへの大量リクエストで正規の利用を妨げる | OAuth2 | REQ-OAUTH2-040、[スケーリング・負荷設計：アドミッションコントロール](../performance/scaling.md#アドミッションコントロール)、[可用性設計：ロードシェディング](../reliability/availability.md#ロードシェディング) | `covered` |
| THREAT-052 | Tampering | 署名アルゴリズムの取り違えを突いて署名検証を回避する | OAuth2, SigningKeys | RFC7518-SIGNATURE-ALGORITHMS、RFC9068-ASYMMETRIC-SIGNATURE | `covered` |
| THREAT-083 | Information disclosure | 登録したバックチャネルログアウト通知先を経由して内部ネットワークへ到達する | OAuth2 | [ログアウト：OIDC セッションの関連付けとログアウトの伝播](../../modules/oauth2/features/logout.md#oidc-セッションの関連付けとログアウトの伝播)、REQ-OAUTH2-025 | `covered` |
| THREAT-084 | Elevation of privilege | リソースサーバーが承認の入口を使い、任意の主体の承認を起票か消費するか、別の資源宛てのトークンで承認を得る | OAuth2, AccessControl | REQ-OAUTH2-062、REQ-OAUTH2-093 | `covered` |
| THREAT-085 | Spoofing | 持ち出した送信者制約付きのトークンを、証明を確かめないリソースサーバーで使う | OAuth2, McpGateway | REQ-OAUTH2-063、REQ-MCPGATEWAY-018、REQ-OAUTH2-079 | `covered` |
| THREAT-086 | Tampering | 人が一件の操作として承認したトークンを、別の対象や引数に使うか、同じ操作を別の業務要求として再実行する | OAuth2 | REQ-OAUTH2-065 | `covered` |
| THREAT-113 | Tampering | `requestState` を書き換えるか承認リクエストの識別子を差し替え、別の利用者、クライアント、登録の承認や別の引数で操作を実行する | OAuth2, McpGateway | REQ-OAUTH2-093、REQ-MCPGATEWAY-014: 状態の認証付き暗号と、IdMagic での参照の照合 | `covered` |
| THREAT-087 | Elevation of privilege | 無効化、パスワードの変更、セッションの失効の後も、発行済みの User のトークンで資源へ到達し続けるか、refresh で取り直す | OAuth2, SharedSignals | REQ-SHAREDSIGNALS-012 | `covered` |
| THREAT-088 | Elevation of privilege | テナントの管理者が配送先に内部のアドレスを指定し、サーバーから内部の資源やメタデータへ到達する | SharedSignals | REQ-SHAREDSIGNALS-017 | `covered` |
| THREAT-089 | Information disclosure | 監査イベントの配送を通じて、個人情報や資格情報がテナントの外へ渡る | SharedSignals, Audit | REQ-SHAREDSIGNALS-016 | `covered` |
| THREAT-134 | Information disclosure | 管理者が許可していないクライアントか利用者のトークンでストリームを作り、テナントのすべての失効を集める | SharedSignals, OAuth2 | REQ-SHAREDSIGNALS-022、REQ-OAUTH2-141 | `covered` |
| THREAT-135 | Tampering | 受信側が別のクライアントのストリームの配送先を変えるか、管理者の停止を外して収集を続ける | SharedSignals | REQ-SHAREDSIGNALS-022、REQ-SHAREDSIGNALS-024 | `covered` |
| THREAT-136 | Information disclosure | 許可を外したか削除したクライアントのストリームへ、失効を送り続ける | SharedSignals, OAuth2 | REQ-SHAREDSIGNALS-026 | `covered` |
| THREAT-137 | Information disclosure | `ssf.manage` を許可したクライアントの資格情報を持ち出し、配送先を攻撃者の宛先へ変えて失効を集める | SharedSignals, OAuth2 | REQ-SHAREDSIGNALS-017、REQ-SHAREDSIGNALS-023、REQ-SHAREDSIGNALS-026: 変更を監査の記録に残し、管理者が停止か許可の取り消しで止める。宛先の所有者は確かめない | `accepted` |
| THREAT-090 | Denial of service | 応答しない配送先への配送が溜まり、ほかのテナントの配送を遅らせる | SharedSignals | REQ-SHAREDSIGNALS-018 | `covered` |
| THREAT-053 | Tampering | XML 署名の構造を組み替え、検証を通したまま別の内容を主張する | Saml, WsFederation | [Saml の設計判断：XML の処理と Assertion の組み立てを自作しない](../../modules/saml/decisions.md#xml-の処理と-assertion-の組み立てを自作しない)、[Saml のセキュリティ：XML の処理](../../modules/saml/security.md#xml-の処理) | `covered` |
| THREAT-054 | Denial of service | 圧縮された受信リクエストの展開でメモリを枯渇させる | Saml | [Saml のセキュリティ：XML の処理](../../modules/saml/security.md#xml-の処理) | `covered` |
| THREAT-158 | Spoofing | 弱いクライアント認証か、署名のない認可の要求を使うクライアントになりすますか、要求の内容を書き換える | OAuth2 | RFC9700-REDIRECT-MATCH、RFC7636-S256、REQ-OAUTH2-008 | `accepted` |

## 鍵と可逆な秘密情報

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-055 | Information disclosure | 暗号文を別テナント、別テーブル、別フィールドへ複製して復号する | DataKeys | [データベース設計：可逆な秘密情報のエンベロープ暗号](../data/database.md#可逆な秘密情報のエンベロープ暗号) | `covered` |
| THREAT-119 | Information disclosure | 別の主体または権限を失った主体が冪等キーを使い、保存済みのクレデンシャルを再生する | System | REQ-SYSTEM-036: 再生前の認証と認可、テナントと主体による照合 | `covered` |
| THREAT-120 | Information disclosure | 冪等応答の保存先から平文のクレデンシャルを読み取る | System, DataKeys | REQ-SYSTEM-036: 応答全体のエンベロープ暗号と鍵の移行 | `covered` |
| THREAT-056 | Elevation of privilege | マスターキー提供元へ到達できないときに平文へ退避する | DataKeys | [データベース設計：可逆な秘密情報のエンベロープ暗号](../data/database.md#可逆な秘密情報のエンベロープ暗号) | `covered` |
| THREAT-057 | Information disclosure | 破棄したはずの鍵で、残った暗号文が復号できる | DataKeys | REQ-DATAKEYS-003、REQ-DATAKEYS-005 | `covered` |
| THREAT-058 | Information disclosure | 管理 API またはエラーレスポンスから鍵素材が出る | DataKeys, SigningKeys | REQ-DATAKEYS-006、[認可設計：レスポンスが決して含まないもの](authorization.md#レスポンスが決して含まないもの) | `covered` |
| THREAT-091 | Denial of service | テナントの管理者や API アクセストークンが DEK の無効化を起動し、テナントのシークレットを読めなくする | DataKeys | REQ-DATAKEYS-008、REQ-DATAKEYS-009 | `covered` |
| THREAT-059 | Denial of service | 鍵提供元の障害が、発行と検証の両方を止める | SigningKeys, OAuth2 | REQ-OAUTH2-039、REQ-SIGNINGKEYS-008、REQ-SIGNINGKEYS-001 | `covered` |
| THREAT-060 | Tampering | 攻撃者の鍵を JWKS へ紛れ込ませ、偽造したトークンを信頼させる | SigningKeys | REQ-SIGNINGKEYS-004、REQ-SIGNINGKEYS-010、REQ-SIGNINGKEYS-011 | `covered` |
| THREAT-083 | Denial of service | 連携先が知らない XML 鍵へ署名を切り替え、フェデレーションした利用者がサインインできなくなる | SigningKeys, WsFederation | REQ-SIGNINGKEYS-006、REQ-SIGNINGKEYS-007、REQ-WSFEDERATION-001 | `covered` |
| THREAT-061 | Information disclosure | 起動時設定のシークレットが、生成した設定リファレンスやログへ出る | System | REQ-SYSTEM-016、REQ-SYSTEM-017、[共通用語集](../../modules/glossary.md) | `covered` |
| THREAT-062 | Information disclosure | 平文の鍵を含むバックアップが、保存先の権限から持ち出される | SigningKeys, DataKeys | REQ-SIGNINGKEYS-012、[SigningKeys の設計判断：平文の鍵素材を含むバックアップの暗号化をデプロイする側の責務にする](../../modules/signing-keys/decisions.md#平文の鍵素材を含むバックアップの暗号化をデプロイする側の責務にする)、[バックアップ、復元、災害復旧の運用手順書](../../runbooks/backup-restore-dr.md) | `planned` |
| THREAT-157 | Tampering | 128 ビットの強度に届かない署名のアルゴリズムを破り、トークンか要求を偽造する | SigningKeys, Saml | [シークレット設計：暗号の棚卸し](secrets.md#暗号の棚卸し) | `accepted` |

## 上流の外部権威

### Directory Connector の委譲認証

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
| --- | --- | --- | --- | --- | --- |
| THREAT-106 | Information disclosure | 配送用の保存先、ログまたは診断から利用者の AD のパスワードが出る | Sourcing, DirectoryConnector | REQ-SOURCING-026、REQ-SOURCING-028、REQ-DIRECTORYCONNECTOR-007 | `covered` |
| THREAT-107 | Spoofing | 別の取り込み元、設定変更前または期限後の結果でログインする | Sourcing, Authentication | REQ-SOURCING-026、REQ-SOURCING-027、REQ-SOURCING-033、REQ-SOURCING-034、REQ-AUTHENTICATION-044 | `covered` |

暗号文は Connector の別の秘密鍵でだけ復号でき、配送の確定時にキューから消す。
期限と削除は、WAL、バックアップとプロセスのメモリからの物理消去を保証しない。
IdMagic の API プロセスと Connector は平文をメモリで扱う信頼の内側であり、その侵害を JWE で防げるとは扱わない。

WS-Trust の代替サインイン名は、本人編集不可で一意な属性から User を解決し、同じテナントの指定 Connector と外部の不変 ID に束縛する。Connector は現在の LDAP の識別子との一致とパスワードの両方を確かめ、同期前の古い識別子や別の Connector に属するアカウントの照合を拒否する（REQ-WSFEDERATION-004、REQ-DIRECTORYCONNECTOR-008）。

### その他の上流の外部権威

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-063 | Spoofing | 未登録の発行者によるアテステーションが受理される | WorkloadIdentity | REQ-WORKLOADIDENTITY-002、REQ-WORKLOADIDENTITY-008 | `covered` |
| THREAT-064 | Spoofing | 署名が不正、または期限切れのアテステーションが受理される | WorkloadIdentity | REQ-WORKLOADIDENTITY-003、REQ-WORKLOADIDENTITY-004 | `covered` |
| THREAT-065 | Elevation of privilege | 主体が複数の関連付けに一致し、意図しない Agent として扱われる | WorkloadIdentity | REQ-WORKLOADIDENTITY-005、REQ-WORKLOADIDENTITY-006 | `covered` |
| THREAT-101 | Elevation of privilege | 発行者情報の入力支援へ内部アドレスや異なる issuer の文書を与え、サーバーから内部資源へ到達するか、別の発行者の鍵を信頼させる | WorkloadIdentity | REQ-WORKLOADIDENTITY-015 | `covered` |
| THREAT-099 | Spoofing | 登録した鍵で署名できる SPIFFE の発行者が、別のトラストドメインの SPIFFE ID を主体として名乗り、そのトラストドメインの主体として対応付けられる | WorkloadIdentity | REQ-WORKLOADIDENTITY-011 | `covered` |
| THREAT-123 | Spoofing | 漏えいした OIDC のワークロードのトークン（Kubernetes の ServiceAccount トークンなど）を、有効期限内に `federated_jwt` のクライアントアサーションとして繰り返し提示し、Agent のクライアントとして認証される | OAuth2, WorkloadIdentity | REQ-OAUTH2-108、REQ-WORKLOADIDENTITY-019 | `accepted` |
| THREAT-124 | Spoofing | 他テナントの発行元の署名鍵か他テナント宛ての WAG で、入口のテナントが保護する MCP リソースへの資格情報が発行される | OAuth2, WorkloadIdentity | REQ-WORKLOADIDENTITY-021、REQ-OAUTH2-110 | `covered` |
| THREAT-125 | Spoofing | 同じ WAG が複数回受理されるか、無効になった発行元の判断が発行に使われる | OAuth2, WorkloadIdentity | REQ-OAUTH2-111 | `covered` |
| THREAT-126 | Elevation of privilege | WAG の署名検証用の外向き接続で内部サービスに到達するか、同じ issuer に属する別の顧客の WAG を受理する | WorkloadIdentity | REQ-WORKLOADIDENTITY-022、REQ-WORKLOADIDENTITY-023 | `covered` |
| THREAT-127 | Elevation of privilege | 外部の基盤で動くエージェントが、対応先の Agent に割り当てのない操作、または無効化や変更後の発行元と対応付けの判断で、Gateway を通じて MCP の操作を実行するか、人の承認やトークン交換の権限を得る | OAuth2, AccessControl, WorkloadIdentity | REQ-OAUTH2-110、REQ-OAUTH2-114、REQ-OAUTH2-115、REQ-WORKLOADIDENTITY-028 | `covered` |
| THREAT-148 | Elevation of privilege | 個別に止めた外部の主体か、複数の条件に一致する主体が、別の対応付けの Agent として発行を受ける | WorkloadIdentity, OAuth2 | REQ-WORKLOADIDENTITY-029 | `covered` |
| THREAT-149 | Elevation of privilege | 停止した Agent、所有者のいない Agent、ガードレールを超える Agent に対応付けた外部の主体が、WAG の経路で発行を受ける | OAuth2 | REQ-OAUTH2-146 | `covered` |
| THREAT-130 | Elevation of privilege | 公開クライアントの Agent（CIMD の AI クライアント）の `client_id` を名乗り、割当のないユーザーがトークンを得るか、Agent に割り当てていない MCP サーバーか `resource` のない要求でトークンを得る。ユーザーのサインインなしに Agent の ID でトークンを得る。割当を取り消した後も発行済みのトークンを使い続ける | IdManagement, OAuth2 | REQ-OAUTH2-122、REQ-OAUTH2-055: 発行と使用時に、有効な MCP サーバーへのユーザーと Agent の両方の段階を確かめ、公開クライアントをユーザーのサインインを経るグラントに限り、読み取りの失敗では拒否する | `covered` |
| THREAT-150 | Elevation of privilege | 認証なしの動的登録で作ったクライアントにユーザーをサインインさせ、管理者が許可も割当もしていないソフトウェアで MCP サーバーのトークンを得る | OAuth2 | REQ-OAUTH2-147: 発行と使用時に、Agent かアプリケーションへの結び付きを確かめ、読み取りの失敗では拒否する | `covered` |
| THREAT-128 | Elevation of privilege | 管理者がアプリケーションを無効にするか割り当てを外した後も、利用者の発行済みのアクセストークンとリフレッシュトークンが、Gateway とリソースサーバーを通り続ける | Application, OAuth2 | REQ-APPLICATION-022、REQ-OAUTH2-116 | `covered` |
| THREAT-066 | Tampering | 取り込みが読み取り専用属性や未対応の操作で内部状態を壊す | Sourcing | REQ-SOURCING-004、RFC7644-PATCH | `covered` |
| THREAT-067 | Elevation of privilege | 上流が書き込んだ属性が動的な所属を通じて未承認の実効ロールへ波及する | Sourcing, IdManagement | REQ-IDMANAGEMENT-091、REQ-IDMANAGEMENT-092、REQ-IDMANAGEMENT-093: 自動所属からの管理ロールを禁止し、業務ロールは現在の設定への明示委任に限る | `covered` |
| THREAT-083 | Elevation of privilege | 上流が同期したグループ所属が、動的な規則を経ずに未承認の実効ロールを直接動かす | Sourcing, IdManagement | REQ-SOURCING-005、REQ-IDMANAGEMENT-092、REQ-IDMANAGEMENT-093: 上流管理の印を保持し、同じ委任の検査を所属の参照へ適用する | `covered` |

## 下流の外部受信者

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-068 | Information disclosure | プロビジョニングタスクが誤った接続先へ個人データを送る | Provisioning | REQ-PROVISIONING-002、REQ-PROVISIONING-015、REQ-PROVISIONING-018 | `covered` |
| THREAT-069 | Tampering | ログアウトトークンを再生し、任意のセッションを落とす | OAuth2 | OIDC-BACKCHANNEL-REPLAY、OIDC-BACKCHANNEL-LOGOUT-TOKEN、REQ-OAUTH2-025 | `covered` |
| THREAT-070 | Tampering | 署名の無い、または検証されないセキュリティイベントが受信側で信じられる | SharedSignals | RFC8417-SET-SIGNED、RFC8417-SET-VERIFY | `covered` |
| THREAT-071 | Information disclosure | ジョブの入出力に混ざった個人データやシークレットが管理 API から出る | Jobs | REQ-JOBS-014、[Jobs の設計判断：管理 API を参照と取り消しに限る](../../modules/jobs/decisions.md#管理-api-を参照と取り消しに限る) | `covered` |
| THREAT-072 | Denial of service | 下流の障害が実行枠を占有し、同じレーンの他の非同期処理を止める | Jobs, Provisioning | REQ-JOBS-005、REQ-JOBS-009 | `planned` |
| THREAT-092 | Information disclosure | Agent が代理実行を通じて上流のトークンを読み出す | UpstreamOAuth | REQ-UPSTREAMOAUTH-016、REQ-MCPGATEWAY-004、REQ-UPSTREAMOAUTH-015 | `covered` |
| THREAT-093 | Elevation of privilege | 代理実行で内部のアドレスやリダイレクト先へトークンを送らせる | UpstreamOAuth | REQ-UPSTREAMOAUTH-009、REQ-UPSTREAMOAUTH-010 | `covered` |
| THREAT-094 | Spoofing | 攻撃者の上流アカウントを被害者の接続へ結ぶ | UpstreamOAuth, OAuth2 | REQ-UPSTREAMOAUTH-004、REQ-UPSTREAMOAUTH-005、REQ-MCPGATEWAY-036: MCP の復旧 URL では連携を開始せず、画面の本人だけが自分の接続を開始する | `covered` |
| THREAT-095 | Denial of service | 回転する更新トークンの競合で接続を壊す | UpstreamOAuth | REQ-UPSTREAMOAUTH-012、REQ-UPSTREAMOAUTH-013 | `covered` |
| THREAT-108 | Elevation of privilege | 別テナントの登録、別の本人の接続、割当のない集約の上流を使い、上流を代理実行する | McpGateway, UpstreamOAuth | REQ-MCPGATEWAY-029、REQ-MCPGATEWAY-034、REQ-UPSTREAMOAUTH-016: 集約の割当は、載せた上流への割当とみなす | `covered` |
| THREAT-139 | Elevation of privilege | 検出する中継先か、そのメタデータが示す URL で、内部のアドレスへ要求を送らせる | UpstreamOAuth | REQ-UPSTREAMOAUTH-010、REQ-UPSTREAMOAUTH-020: 公開アドレスの HTTPS だけへ接続し、リダイレクトを追わず、応答の本文を返さず、回数を制限する | `covered` |
| THREAT-140 | Spoofing | 中継先か要求の改変が、利用者を攻撃者の認可サーバーへ誘導するか、別の認可サーバーの認可コードを攻撃者へ送らせる | UpstreamOAuth | REQ-UPSTREAMOAUTH-004、REQ-UPSTREAMOAUTH-020、REQ-UPSTREAMOAUTH-021: 管理者が確かめた発行者に束縛し、エンドポイントを保存の時点で読み直し、応答の `iss` を照合する | `covered` |
| THREAT-141 | Information disclosure | 検出で得たトークンを、保護リソースと異なる上流へ送らせる | UpstreamOAuth | REQ-UPSTREAMOAUTH-005、REQ-UPSTREAMOAUTH-016: `resource` を指定して取得し、その外の URL へ送らない | `covered` |
| THREAT-109 | Information disclosure | 上流 URL、DNS、リダイレクトを使って内部資源や別の宛先へ資格情報を送らせる | McpGateway, UpstreamOAuth | REQ-MCPGATEWAY-033、REQ-UPSTREAMOAUTH-010 | `covered` |
| THREAT-110 | Denial of service | MCP の応答を無制限に開くか過大な本文を送り、Gateway の受付資源を占有する | McpGateway | REQ-MCPGATEWAY-004、REQ-MCPGATEWAY-040 | `covered` |
| THREAT-111 | Denial of service | MCP の中継のメモリ枯渇やプロセスの停止が、認証も同時に停止させる | McpGateway, System | REQ-MCPGATEWAY-040: Gateway は API と別のプロセスと DB で動く。共用する配置では、テナントごとに同時転送数と要求数を制限する | `covered` |
| THREAT-115 | Information disclosure | 管理者が登録した MCP の `resource`、DNS、リダイレクトを使い、一覧の取得で内部資源へ接続させるか、IdMagic を信頼しない宛先へトークンを送らせる | OAuth2 | REQ-OAUTH2-095 | `covered` |
| THREAT-116 | Elevation of privilege | MCP サーバーが受け取った一覧取得用のトークンを、IdMagic の introspection、トークン交換、管理 API、または別の資源で使う | OAuth2 | REQ-OAUTH2-096 | `covered` |
| THREAT-117 | Elevation of privilege | `aud` だけを検査する MCP サーバーで、一覧取得用のトークンにより `tools/list` 以外の操作が通る | OAuth2 | REQ-OAUTH2-096: 寿命を 60 秒、スコープを空にし、IdMagic は `tools/list` だけを送る。MCP サーバー側の認可は IdMagic の外にある | `accepted` |
| THREAT-121 | Information disclosure | `proxy` の一覧応答が、未割当のツール定義を含むか、別の認可コンテキストへ共有キャッシュされる | OAuth2, McpGateway | REQ-MCPGATEWAY-015: トークンのスコープによる定義の選択、検査前の本文の非公開、private と no-store。ext_authz は対象外 | `covered` |
| THREAT-114 | Denial of service | Agent が承認の必要な `tools/call` を繰り返し、本人へ承認の依頼のメールを大量に送らせる | OAuth2 | REQ-OAUTH2-093: 関係の判定の後に限り、同じ操作の重複を除き、保留中を一人 10 件に限る。上限までの通知は防がない | `accepted` |
| THREAT-096 | Spoofing | 偽の発見結果を取り込ませ、未登録の主体を管理済みの Agent として扱わせるか権限を得る | IdManagement | REQ-IDMANAGEMENT-095、REQ-IDMANAGEMENT-098、REQ-IDMANAGEMENT-101 | `covered` |
| THREAT-097 | Denial of service | 取り込みの件数と未来の時刻で台帳を埋めるか、以後の観測を止める | IdManagement | REQ-IDMANAGEMENT-096、REQ-IDMANAGEMENT-097、REQ-IDMANAGEMENT-102 | `covered` |
| THREAT-098 | Elevation of privilege | 持ち出した送信者制約付きのトークンをゲートウェイへ持ち込み、別の鍵へ束縛し直す | OAuth2, McpGateway | REQ-OAUTH2-056、REQ-OAUTH2-079 | `covered` |
| THREAT-102 | Tampering | 人が承認した操作を再送、並行要求、ゲートウェイの再起動や上流の自動再試行で二度実行する | OAuth2, McpGateway, UpstreamOAuth | REQ-OAUTH2-065、REQ-MCPGATEWAY-013、REQ-MCPGATEWAY-007、REQ-UPSTREAMOAUTH-016 | `covered` |
| THREAT-131 | Elevation of privilege | Gateway の REST の引数やツール名で、選択していない操作か別の宛先を実行するか、本人以外の資格情報を使う | McpGateway, UpstreamOAuth | REQ-MCPGATEWAY-023、REQ-MCPGATEWAY-024、REQ-UPSTREAMOAUTH-016: 明示選択と固定宛先、既存の段階と規則、本人の接続か登録した宛先への交換 | `covered` |
| THREAT-138 | Spoofing | DPoP の必須を宣言しない MCP サーバー宛ての Bearer トークンが盗まれ、期限までほかの提示者に使われる | OAuth2 | REQ-OAUTH2-137、REQ-OAUTH2-133: 宣言した MCP サーバーでは束縛を必須とし、宣言がなければ有効期間を最長 600 秒に限る。提示者は区別できない | `accepted` |
| THREAT-142 | Spoofing | 別の IdP とつなぐ Gateway に、同じ IdP の ID トークンか別の宛先のアクセストークンを提示し、ツールを呼び出す | McpGateway | REQ-MCPGATEWAY-025、REQ-MCPGATEWAY-026: 発行者、宛先、署名の方式と `typ` の検証、`at+jwt` 以外でのスコープのクレームの必須、上流の間での宛先の重複の拒否 | `covered` |
| THREAT-143 | Elevation of privilege | 管理の構成の Gateway で、あるテナントのセッション、トークン、コネクタの識別子を使い、別のテナントの設定、資格情報、接続を読み書きする | McpGateway, UpstreamOAuth | REQ-MCPGATEWAY-029: 経路によるテナントの決定、テナントと画面に束縛した cookie、テナントの発行者と公開 URL の検証、テナントに限った保存先 | `covered` |
| THREAT-144 | Information disclosure | テナントの管理者が上流に内部のアドレスを登録し、別のテナントの内部網やクラウドのメタデータを読む | McpGateway | REQ-MCPGATEWAY-033: 接続時のアドレスの検査と、運用者が明示した範囲だけの許可 | `covered` |
| THREAT-145 | Tampering | 管理者のブラウザーに別のサイトから変更の要求を送らせるか、設定の値にスクリプトを含めて管理画面で動かす | McpGateway | REQ-MCPGATEWAY-029: `Origin` と CSRF の値の検証。画面は値を文字として描き、Content Security Policy で自身のスクリプトだけを許す | `covered` |
| THREAT-146 | Elevation of privilege | 規則を厳しくした後も、設定を読めない台が古い規則で許可し続ける | McpGateway | REQ-MCPGATEWAY-031: 1 秒ごとの版の確認と、確認できないときの拒否 | `covered` |
| THREAT-147 | Elevation of privilege | 別の IdP で無効にした本人の接続が残り、発行済みのトークンで使われる | McpGateway, UpstreamOAuth | REQ-MCPGATEWAY-037: 管理者による接続の削除。発行済みのトークンの期限までの利用は、削除するまで防がない | `accepted` |
| THREAT-151 | Tampering | バージョンのヘッダーと本文を食い違わせ、Gateway と上流に別の方法やツールとして読ませる | McpGateway | REQ-MCPGATEWAY-002、REQ-MCPGATEWAY-042: 判定を本文だけで行い、ヘッダーと本文の食い違い、重複キー、対応しないバージョンの宣言を拒否し、本文を変えずに送る | `covered` |
| THREAT-152 | Spoofing | 別の利用者の `Mcp-Session-Id` を付けて、従来のバージョンの上流に残るその利用者の状態を読み書きする | McpGateway | REQ-MCPGATEWAY-042: Gateway は要求ごとに自分のトークンで判定する。利用者ごとの状態を持つ上流は、`downstream` のトークンの主体とセッションの対応を確かめる | `accepted` |
| THREAT-132 | Information disclosure | ログイン連携型 Gateway が未選択の接続先や別テナントの割当を ID トークンから読む | Application, OAuth2 | REQ-APPLICATION-023、REQ-OAUTH2-138 | `covered` |
| THREAT-133 | Elevation of privilege | Gateway のセッションに残った古い段階のクレームで、割当を縮小した後も上位のツールを呼び出す | OAuth2, Provisioning | REQ-OAUTH2-138: ID トークン発行時の再評価。Gateway のセッションの短縮と SCIM による停止を運用で設定する | `accepted` |

## 永続化と非同期実行

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-073 | Tampering | 入力が問い合わせの構造として解釈される | 全モジュール | [データベース設計：ポートとアダプター](../data/database.md#ポートとアダプター) | `covered` |
| THREAT-074 | Repudiation | 状態は変わったのに、対応する監査イベントが残らない | Audit, SigningKeys | REQ-SIGNINGKEYS-010（署名鍵の無効化の発行）、REQ-AUDIT-008（追記失敗の検知）。保存と配信の間の停止による欠落は残る | `planned` |
| THREAT-075 | Tampering | 再試行と再取得によって副作用が重複して起きる | Jobs | REQ-JOBS-003、REQ-JOBS-004、REQ-JOBS-007 | `covered` |
| THREAT-076 | Denial of service | 有効期限を過ぎた一時データの滞留が保存容量を圧迫する | Jobs, OAuth2, Authentication | [可用性設計：共有状態](../reliability/availability.md#共有状態) | `covered` |

## 運用者と制御面

| ID | 分類 | 脅威 | モジュール | 制御 | 状態 |
|---|---|---|---|---|---|
| THREAT-077 | Elevation of privilege | 実行環境を取得した者が、HTTP を経ずに任意の状態を作る | Seeding | [認可設計：テナント境界](authorization.md#テナント境界) | `accepted` |
| THREAT-078 | Tampering | 本番で開発用の構成や環境変数由来のシークレットが使われる | Seeding | REQ-SEEDING-005、REQ-SEEDING-007、REQ-SEEDING-008 | `covered` |
| THREAT-079 | Tampering | 適用が、運用中に加えた変更を黙って上書きする | Seeding | REQ-SEEDING-009、REQ-SEEDING-010 | `covered` |
| THREAT-080 | Information disclosure | 指標の公開先からテナントの活動が推測される | System | [監視設計：監視する層](../observability/monitoring.md#監視する層) | `covered` |
| THREAT-081 | Tampering | 一部のプロセスだけが検証されない設定値で起動する | System | REQ-SYSTEM-016、[バックエンド設計：モジュールの内部構造](../application/backend.md#モジュールの内部構造) | `covered` |
| THREAT-156 | Information disclosure | 内部のネットワークへ入った者が、構成要素の間の平文の通信を読むか、長期の資格情報でデータベースへ接続する | System | [ネットワーク設計：内側の通信](../infrastructure/network.md#内側の通信) | `accepted` |
| THREAT-082 | Tampering | 取り込んだ依存物と配布する成果物の来歴を確かめられず、差し替えを識別できない | 全モジュール | [コーディングスタイル：新しい依存関係の利点と負担を比べる](../../development/coding-style.md#新しい依存関係の利点と負担を比べる) | `planned` |
| THREAT-129 | Elevation of privilege | 転送プロキシを設定した運用で、宛先の検査の後にプロキシがその宛先を別のアドレスへ解決し、内部の資源へ到達する | System | REQ-SYSTEM-038: 接続の前に宛先の全アドレスを公開 IP と検査し、検査を通らない宛先はプロキシ経由でも拒否する。検査とプロキシ側の解決のずれは、運用者が信頼して選ぶプロキシの責任として受け入れる | `accepted` |
| THREAT-103 | Tampering | 古い観測、別のドメインの観測、構成や署名鍵を変える前の照合を、現在の Entra への反映の証拠として示し、未適用の構成で利用者を切り替える | WsFederation | REQ-WSFEDERATION-001 | `covered` |
| THREAT-104 | Spoofing | 管理者が手で書いた観測文書で、Entra に適用していない構成を一致と示すか、Entra を戻していないドメインの解除を通す | WsFederation | REQ-WSFEDERATION-001: 手動で取り込んだ観測であることの表示、レルム探索を優先する解除の判定 | `accepted` |
| THREAT-105 | Tampering | Microsoft の非公式のレルム探索の応答が変わるか誤り、Entra がまだ IdMagic へ送るドメインの解除を許す | WsFederation | REQ-WSFEDERATION-001: `Managed` と IdMagic を指さない `Federated` だけを根拠にし、そのほかは観測記録へ戻る判定。運用者の設定だけが決める探索の URL | `covered` |

段階 2 と 3 では、クラウドのロードバランサーと frontend の間に、ネットワークで制限する信頼境界を置く。
Cloud Run はデフォルトの公開 URL を無効にし、GKE の Ingress は frontend の Service だけを指す設計とする。
構成ファイルはまだ無く、ロードバランサーを迂回する接続が拒否されることは、構成を作った時点で適用先で観測する。
シークレット供給とアクセス権の分離は[シークレット設計](secrets.md#起動時シークレットの供給元)に従う。

## 受容した残留リスク

**THREAT-152（従来のバージョンのセッション）**：Gateway は、セッションの識別子と利用者の対応を保存しない。
識別子は上流が推測できない値で作り、本人のクライアントにだけ返る。
識別子が漏れても、呼び出せるツールは自分のトークンの範囲に限られる。

**THREAT-133（ログイン連携型 Gateway の古いクレーム）**：割当の縮小は Gateway が IdMagic へログインし直すまで反映されない。
Gateway のセッションを短く設定し、利用者の無効化と削除は SCIM で伝える（[ADR-ARCH-008](../architecture/decisions.md#adr-arch-008)）。
Cloudflare の実機によるセッションの停止は未検証である。
再検討の条件は、Gateway が割当変更の通知を受け取れるようになるか、再ログインまでの遅延を許容できない利用要件が生じたときである。

**THREAT-138（束縛のない MCP のトークン）**：登録で DPoP を必須にするのは、MCP サーバーがメタデータで必須と宣言したときだけである。
必須をデフォルトにすると、DPoP を使わない MCP クライアントや Gateway が、名前と URL だけの登録ではつながらない（[REQ-OAUTH2-137](../../modules/oauth2/features/admin-access.md#req-oauth2-137-接続先は-dpop-の束縛を求めるかを持つ)）。
トークンは宛先を一つに限り、最長 600 秒で失効する。
送信者の束縛が要る接続先では、MCP サーバーのメタデータで宣言するか、管理 API で必須にする。
**再検討の条件**は、主要な MCP クライアントが DPoP に対応したとき、または 600 秒の悪用を許容できない利用要件が生じたときである。

**THREAT-117（`aud` だけを検査する MCP サーバーでの一覧取得用のトークン）**：トークンが MCP サーバーの何を許すかは、その MCP サーバーの認可が決め、IdMagic の外にある。
IdMagic は、スコープを持たず 60 秒で失効するトークンを、PRM で IdMagic を認可サーバーと宣言した宛先へ `tools/list` のためだけに送ることで影響を限る。
専用のスコープを MCP の仕様が定めていないため、それ以上の限定はできない。
**再検討の条件**は、MCP の仕様か拡張が一覧取得専用のスコープまたは主体の区別を定めたとき、または定期的な取得でこのトークンを繰り返し発行するようになったときである。

**THREAT-123（OIDC のワークロードのトークンの再生）**：`federated_jwt` は `jti` で一度だけの受理を確かめない。
Kubernetes の投影 ServiceAccount トークンは kubelet が有効期間の 8 割まで同じものを使い回し、Pod の中の複数の要求と再試行が同じトークンを送るためである。
Keycloak も Kubernetes のトークンでは再生を確かめず、Microsoft Entra ID は定めていない。
影響は、`aud` をテナントの発行者識別子だけに限ってほかの宛先向けのトークンを使わせないことと、信頼設定の最大 TTL で漏えいの窓を短くすることで限る。
漏えいに気づいたら、管理者は関連付けか信頼設定を無効化する。
**再検討の条件**は、Kubernetes が要求ごとに異なるトークンを配る手段を標準にしたとき、または利用者が発行基盤ごとに一度だけの受理を選びたいと求めたときである。

`accepted` は、制御を設けないことを意図して選んだ行である。それぞれについて、選んだ理由と、その選択を見直すべき条件を書く。**条件が書かれていない受容は、受容ではなく放置である。**

**THREAT-004（ブラウザーが保持するアクセストークン）** — 純粋な単一ページアプリの RP として、アクセストークンをブラウザーに保持することを受け入れている。BFF を挟むとセッション状態を持つ層が増え、IdP 自身の可用性と復旧の経路が複雑になるからである。影響は短命なトークンと `no-store` で限定する。**再検討の条件**は、より長命なトークンをブラウザーへ渡す必要が生じたとき、または管理コンソールが単一ページアプリ以外の形態を持つときである。

**THREAT-008（ログイン画面の模倣）** — IdP 単独では、利用者が別のサイトへ資格情報を入力することを防げない。フィッシングに耐える要素として WebAuthn を提供するが、その利用はテナントの選択である。**再検討の条件**は、フィッシング耐性のある要素をテナントへ強制できるポリシーを持ったときである。

**THREAT-011（平文への降格）** — `Strict-Transport-Security` は TLS を終端する側が設定する。同梱のゲートウェイは、[単一ホストの構成](../../runbooks/single-host.md)のように自分で TLS を終端するときに付ける。バックエンドはデフォルトで付けない。平文の `http` を使う開発環境に影響させないためである。残るリスクは、別の機器が TLS を終端する構成で、運用者がその機器にもバックエンドにもヘッダーを設定しない場合に限る。**再検討の条件**は、発行者の URL が HTTPS であることを起動時の検査で必須にするときである。

**THREAT-034（漏洩パスワードの使い回し）**：パスワードを決めるときは、同梱の辞書、利用者の識別子、製品名との照合が常に働き、よくあるパスワードを拒否する。辞書は頻出のものに限るので、漏洩したパスワードのすべては拒否できない。外部の HIBP を使う照合はデフォルトで無効であり、有効にしても障害時はフェイルオープンする。HIBP の照合は、パスワードを決めるときに加えてサインインのときにも行い、漏洩したパスワードでの認証を[利用者のリスク](../../modules/authentication/features/user-risk.md)として記録するが、サインインを止めるのは、管理者がそれを条件にしたサインインポリシーの規則を作ったときだけである。外部への依存をデフォルトで持ち込まないという判断の帰結として、**デフォルトの構成では、辞書にない漏洩パスワードを拒否せず、漏洩したパスワードでのサインインも検出しない**ことを受け入れている。**再検討の条件**は、規制がこの照合を要求するとき、または外部へ接続せずに漏洩パスワードの全体と照合できるようになったときである。

**THREAT-153（TOTP のコードの有効時間）**：TOTP のコードは、前後 1 ステップの時計のずれを許すので、最長 90 秒受け付ける。ASVS 6.5.5 が求める 30 秒を満たさない。30 秒に限ると、時計が少しずれた端末の利用者と、ステップの変わり目に入力した利用者が、正しいコードを拒否される。比較した製品も同じ幅か、それより広い幅を許す。一度受け付けたコードと、それより古いステップのコードは、どの操作でも二度と受け付けないので、残るリスクは、利用者が入力したコードを、本人の送信より先に攻撃者が使う場合に限る。この攻撃は有効時間を 30 秒にしても成立し、フィッシングに耐える WebAuthn で防ぐ。**再検討の条件**は、時計のずれによる失敗がまれだと運用の記録で確かめられたときである。

**THREAT-154（パス形式のテナントの Cookie）**：パス形式のテナントの Cookie は、`__Host-` ではなく `__Secure-` 接頭辞を使う。`__Host-` は `Path=/` を条件とし、同じホストの上のテナントの Cookie を `Path` で分けられなくなるからである。`__Secure-` は平文の HTTP からの書き込みを防ぐが、同じ親ドメインの別のホストが `Domain` を付けて書き込むことは防がない。攻撃者は、別のホストを支配すれば、自分のセッションの Cookie を利用者のブラウザーへ書き込める。親ドメインを信頼できない相手と共有する組織は、サブドメイン形式のテナントを使う。**再検討の条件**は、パス形式のテナントを廃止するか、テナントの識別を Cookie の名前に移すときである。

**THREAT-155（ログインセッションの作り方と期限）**：ログインセッションは、ASVS の四つの要件を文面どおりには満たさない。

- セッションの ID は UUID v4 で、乱数は 122 ビットである。ASVS は 128 ビット以上を求め、UUID を認めない。ID は暗号論的な乱数源から作り、1 時間で期限が切れ、推測はサーバーへの要求でしか試せないので、6 ビットの差は攻撃の成否を変えない。
- ログインのたびに新しい ID を作るが、同じブラウザーの前のセッションは期限まで残す。ステップアップ認証と第二要素の完了では ID を変えない。前のセッションを終えると、そのセッションに結び付いた RP へログアウトが伝わり、`prompt=login` の再認証だけで利用中のアプリケーションからサインアウトされる。認証の前に作った ID を引き継ぐことはないので、セッションの固定は成り立たない。
- 本人による個別の失効には再認証を求めない。失効は権限を減らす操作であり、盗んだセッションでできるのは本人をサインアウトさせることに限られる。すべてのセッションの一括の失効には求める。
- 統合 Windows 認証は、利用者の操作なしにセッションを作る。管理者が有効にしたテナントの、許可したネットワークだけで動く。

**再検討の条件**は、セッションの期限を 1 時間より延ばすか、セッションの保存の形を変えるときである。

**THREAT-156（内側の通信）**：TLS を終端した内側では、ゲートウェイと API の間が平文であり、単一ホストの構成では PostgreSQL への接続も平文である。PostgreSQL、OpenBao、Vault には、運用者が渡す期限の長い資格情報で接続する。単一ホストではどちらの通信もホストの外へ出ず、クラスターではネットワークポリシーが相手を限る。構成要素ごとの証明書の配布と更新は、その失敗がサービスの停止になる負担に見合わない。ホストかクラスターのネットワークへ入った者は、通信を読める。データベースを別のホストに置くときは TLS を必須にする。**再検討の条件**は、互いに信頼しない処理を同じネットワークに置くか、サービスメッシュを導入するときである。

**THREAT-157（署名の強度）**：署名鍵の RSA 2048 ビットの強度は約 112 ビットであり、ASVS が求める 128 ビットに届かない。NIST は 2030 年までの使用を認めており、3072 ビットにすると、対応を確かめていない接続先で検証が失敗するおそれがある。署名は短命なトークンとアサーションに限るので、将来の解読で過去の署名を偽る価値も小さい。SAML の SP の要求では、古い SP のために RSA-SHA1 の署名も検証する。衝突を作られても、応答は登録した宛先にだけ送る。**再検討の条件**は、2030 年が近づくか、主要な接続先が 3072 ビットか ES256 に対応したと確かめられたときである。

**THREAT-158（クライアントに求める強さ）**：ASVS は Level 3 で、すべてのクライアントに PAR、非対称鍵のクライアント認証、用途に合う `response_mode` だけの許可を求める。IdMagic は FAPI 2.0 のクライアントにだけこれを強制し、ほかでは管理者が選ぶ。公開クライアントと `client_secret` しか扱えない製品をつなげなくなるからである。公開クライアントには PKCE を、すべてのクライアントにはリダイレクト先の完全一致を求める。`authorization_details` は、PAR を使わなければブラウザーで書き換えられるが、書き換えた内容を利用者が同意の画面で確かめる。同意済みのスコープでは同意の画面を省くので、端末で動く公開クライアントのリダイレクト先を乗っ取った者は、利用者に気付かれずに認可を得られる。毎回尋ねると、利用者が内容を読まずに許可するようになる。**再検討の条件**は、非対称鍵のクライアント認証が接続先の製品に広まったときである。

**THREAT-159（パスワードだけのサインイン）**：新しいテナントのサインインポリシーは空で、第二要素を求めない。最初から求めると、登録の許可を発行する管理者がまだいないテナントで、誰もサインインできなくなる。制御面の操作には、ポリシーによらず第二要素を求める。テナントの管理者がポリシーを決めるまで、利用者はパスワードの辞書の照合と流量の制限だけで守られる。**再検討の条件**は、管理者の許可なしに安全に第二要素を登録できる流れを作ったときである。

**THREAT-160（管理者が決める初期パスワード）**：管理者は User を作るときに初期パスワードを決める。本人は最初のサインインでパスワードを変えるが、管理者は、その必須操作を解除して初期パスワードを使わせ続けるか、本人より先にサインインして自分の選んだ値に変えられる。User を作れる管理者は、もともと強く信頼する相手である。User の作成と必須操作の解除は、操作した管理者とともに監査イベントに残る。解除を禁じても先にサインインする方法は防げず、対話のサインインをしない User を作れなくなる。管理者に値を決めさせない方式は、本人に届くメールを前提にするので、メールのない環境で User を作れなくなる。**再検討の条件**は、本人がリンクから初めのパスワードを決める方式を入れるときか、利用者を管理者からも守ることを製品の要件にするときである。

**THREAT-077（実行環境を取得した者）** — `Seeding` は権限ではなく実行環境そのものを境界とする。プロセスを起動できる者は既にデータベースへ到達できるので、この経路を塞いでも実効的な防御にならない。**再検討の条件**は、`Seeding` に HTTP の入口を与えるときである。

**THREAT-067 と THREAT-083（承認済みの業務ロールへの上流の影響）**：未承認のロールと管理ロールへの波及を防いだ後も、管理者が委任した業務ロールは、属性や所属を書ける上流が取得者を決められる。
業務用途の自動付与を残すため、この影響を明示承認した範囲で受け入れる。
再検討の条件は、連携元ごとに委任の範囲を限定する必要が生じたときである。
詳細は [IdManagement の設計判断](../../modules/identity-management/decisions.md#自動所属の業務ロールを明示的に委任する) が定める。

**THREAT-104（手で書いた観測文書）**：観測文書の取り込みは、文書が Graph から得たものであることを確かめない。
IdMagic に Graph の資格情報を持たせず、Entra へ書き込まない方式を選んだ帰結である。
照合を Entra の状態の保証として表示せず、手動で取り込んだ時点の事実として、取得時刻、確認時刻、観測したテナントとともに示す。
取り込みは `wsfed:write` を持つ管理者に限り、取り込み自体は信頼設定を変えない。
ドメインの解除は、レルム探索で確かめられないときだけ観測記録を根拠にし、探索が IdMagic を指すと答えれば観測記録を問わずに拒否する。
Microsoft Entra ID のアプリ登録は、確認した全ドメインをロックした RP と照合し、初期割り当てと同時に確定する。
連携した RP は汎用のアプリ削除から保護し、最後のドメインを解除する場合は、RP を固定して管理者が確認した Application ID と照合する。 [Microsoft 365 の登録](../../modules/application/features/catalog.md#管理者による-microsoft-entra-id-のアプリケーションの登録) [ドメインの解除](../../modules/ws-federation/features/relying-party.md#操作)
観測を偽って通せるのは、同じ権限で解除を要求できる管理者自身なので、権限の昇格にはならず、自分のテナントの利用者の締め出しに留まる。
再検討の条件は、照合の結果をほかの自動の判断（署名鍵の切り替えの許可など）の入力にするとき、または Graph を IdMagic から読む方式を採るときである。

**THREAT-137（受信側の資格情報の漏えい）**：SSF は受信側が配送先を自身で決める標準なので、資格情報を持つ者は配送先を変えられる。
宛先を管理者の承認制にすると、標準の手順だけでは接続を終えられない。
影響は、許可できる者を管理者に限ることと、SET に主体の識別子と理由のほかの個人情報を含めないことで限る。
漏えいに気づいたら、管理者はストリームを無効化し、クライアントの許可を外すか資格情報を替える。
**再検討の条件**は、クライアントごとに配送先のホストを制限したいという要求が出たとき、または `email` などの個人情報を主体に含めるときである。

## 見直す条件

この文書は書いた直後から古くなる。次のいずれかが起きた変更は、脅威モデルの見直しを伴う。

- **新しい信頼境界が増える。** 新しい実行単位、新しい外部依存、新しいネットワーク経路。
- **主体の種類が増えるか、既存の主体が新しい境界へ到達できるようになる。** [認可設計](authorization.md) の主体の表かスコープの語彙が変わるとき。
- **新しい外部連携が加わる。** 上流の権威、下流の受信者、新しいプロトコルのバインディング。
- **資産が増える。** 新しい種類のシークレット、個人データ、または後から証明を求められる記録を持つとき。
- **`accepted` の再検討の条件が満たされる。**

この義務は [仕様先行の開発ワークフロー](../../development/workflow.md) の現在状態の同期に含まれる。`planned` の行は、応える規範が書かれた時点で `covered` へ移し、`Controls` にその規範 ID を入れる。`—` のまま `covered` になる行は無い。
