# 署名鍵のライフサイクル

## 概要

この文書は、署名鍵のローテーション、期限切れの鍵のアーカイブ、検証用の鍵の無効化の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 管理者による即時のローテーション、定期実行のバッチによるローテーションとアーカイブ、検証用の鍵の即時の無効化 |
| 行為者 | テナント管理者（ローテーションと無効化）、System 管理者（バッチの起動）、スケジューラー（定期実行） |
| 扱わないもの | 鍵の分離の規則は[テナントと用途による鍵の分離](separation.md)が、提供元の選択は[鍵の提供元と健全性](provider.md)が扱う |

## モデル

鍵の集合（テナント、用途、スコープの組）は、それを使う主体と同時に作り、主体が存在する間は必ず `Active` の鍵を一つ持つ。
JWKS、メタデータ、署名の入口は鍵を作らない。
RP と SP は公開鍵か証明書を最初の署名より前に取得して保持するので、最初の署名で鍵を作ると、保持した鍵の集合でその署名を検証できない。

| 主体 | 鍵を作る時点 | 用途とスコープ |
| --- | --- | --- |
| テナント | System 管理者によるテナントの作成と、IdP の起動時の default テナントの確認 | `signing`、`oidc_signing`、`id_jag_signing`、`ssf_signing`、`xml_federation_signing` の `default` |
| SAML の追加の IdP プロファイル | 管理者によるプロファイルの作成 | `xml_federation_signing` のプロファイル ID |
| マネージド型 Gateway の資源登録 | 管理者によるマネージド型の登録 | `mcp_gateway_dpop` の資源登録 ID |

SAML の `default` のプロファイルと WS-Federation は、テナントの `xml_federation_signing` の `default` を使う。

ローテーションは、古い有効な鍵を同じ処理の中で検証用に降格させ、重複期間を設ける。
JWKS の利用者と RP は、ローテーションの直前に発行されたメッセージも検証できる。

共有する XML 鍵（`xml_federation_signing` の `default`）は、公開と切り替えを二つの操作に分ける。
管理 API の `action` を省略した XML のローテーション要求は準備を行い、`Prepared` の証明書を先に公開する。
管理者は共有鍵を使うすべての連携先へ新しい証明書を登録し、`action: activate`、準備済みの `kid`、`trust_updated: true` を指定して切り替える。
準備した候補がある間も、メタデータと証明書ダウンロードの有効な証明書は現在の署名鍵に対応する。
SAML 専用プロファイルのスコープでは、即時のローテーションと二段階のローテーションを選べる。
定期実行のバッチは、XML 鍵の集合ではスコープを問わず準備までを行い、有効化しない。
連携先が新しい証明書を登録したかを、バッチは確かめられないからである。
最初の世代は `Active` として作り、その交代候補は `Prepared` として作る。

| 値 | デフォルト | 設定 |
| --- | --- | --- |
| ローテーションの間隔 | 90 日 | `idmagic-batch signing-key-lifecycle` の `-cadence-days` |
| 公開の重複期間 | 7 日 | `-grace-days`。間隔より短くなければならない |
| アーカイブした鍵素材の保管 | 少なくとも 7 年 | 設定はない。個別に完全に削除するインターフェースも、アーカイブした鍵を消す処理もない |

`Archived` に達した鍵素材は、退役した鍵で署名された監査のトークンを検証できるように保管する。
公開鍵と証明書の一覧には、有効な鍵と、期限の切れていない検証用の鍵を含め、`Archived` の鍵は含めない。

## 状態遷移

### SigningKeyLifecycle

署名鍵は `Active` からローテーションによって `Verifying` へ遷移し、公開の重複期間を過ぎると JWKS から外れて `Retired` になり、アーカイブの実行で `Archived` に移る。
管理者が検証用または準備済みの鍵を無効化すると、その鍵は直ちに `Archived` になり、`SigningKeyDisabled` を発行する。
遷移の表の `SigningKeyRetired` は時刻による判定の名前であり、ドメインイベントとしては発行しない。

<!-- spec:state-machine backend/signingkeys/domain/testdata/SigningKeyLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| Active | initial | 新しいメッセージへの署名に使う。テナント、用途、スコープの組ごとに 1 本だけ存在する |
| Prepared | — | メタデータに事前公開する XML 鍵。署名には使わず、集合ごとに一つだけ存在する |
| Verifying | — | 署名には使わないが、JWKS とフェデレーションメタデータに載せて検証に使う |
| Retired | — | 公開の重複期間（`expires_at`）を過ぎ、JWKS から除外した。公開しない |
| Archived | terminal | 監査保管。退役した鍵で署名された監査トークンを検証できるよう鍵素材を保持する |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| Active | SigningKeyRotated | — | Verifying |  |
| Prepared | SigningKeyRotated | 管理者が信頼の更新を確認した | Active |  |
| Prepared | 管理者による無効化 | — | Archived | SigningKeyDisabled を発行し、鍵素材を保持する |
| Verifying | SigningKeyRetired | `expires_at` を過ぎた | Retired |  |
| Retired | SigningKeyArchived | — | Archived |  |
| Verifying | 管理者による無効化 | — | Archived | SigningKeyDisabled を発行し、鍵素材を保持する |
| Retired | 管理者による無効化 | — | Archived | SigningKeyDisabled を発行し、鍵素材を保持する |

| State | ローテーション | 検証用の鍵の無効化 | 重複期間の経過 | アーカイブの実行 | 確認付きの有効化 |
| --- | --- | --- | --- | --- | --- |
| Active | → Verifying（共有 XML 以外）<br>拒否：400 invalid_request（共有 XML） | 拒否：400 invalid_request | 何もしない | 何もしない | 何もしない |
| Prepared | 何もしない | → Archived | 何もしない | 何もしない | → Active |
| Verifying | 何もしない | → Archived | → Retired | 何もしない | 拒否：400 invalid_request |
| Retired | 何もしない | → Archived | 何もしない | → Archived | 拒否：400 invalid_request |
| Archived | 何もしない | 何もしない | 何もしない | 何もしない | 拒否：400 invalid_request |

<!-- /spec:state-machine -->

## 操作

### 主体の作成による鍵の作成

#### REQ-SIGNINGKEYS-016 鍵は、それを使う主体と同時に作り、最初の署名より前から公開する

- System 管理者がテナントを作成したとき、SigningKeys は、作成の応答を返す前に、そのテナントの `signing`、`oidc_signing`、`id_jag_signing`、`ssf_signing`、`xml_federation_signing` の `default` のスコープの `Active` の鍵を作る。
- IdP が起動したとき、SigningKeys は、default テナントの同じ五つの用途の `default` のスコープのうち、`Active` の鍵がないものの鍵を作る。
- 管理者が SAML の追加の IdP プロファイルを作成したとき、SigningKeys は、プロファイルを保存する前に、`xml_federation_signing` のそのプロファイルのスコープの `Active` の鍵を作る。
- 管理者がマネージド型の接続先を登録したとき、SigningKeys は、登録を保存する前に、`mcp_gateway_dpop` のその登録のスコープの `Active` の鍵を作る。
- クライアントが JWKS、SAML のメタデータ、署名証明書を取得したとき、SigningKeys は、鍵を作らずに作成済みの鍵だけを返す。
- `Active` の鍵がない用途とスコープの組で署名を要求された場合、SigningKeys は、鍵を作らずに署名を失敗させる。
- **例**：EX-SIGNINGKEYS-016-01

### 管理者による署名鍵のローテーション

#### REQ-SIGNINGKEYS-001 署名鍵をローテーションしても以前の kid は JWKS に残る

- 事前公開を要求しない鍵の集合では、管理者が署名鍵をローテーションしたとき、SigningKeys は、指定した用途（省略時は `signing`、または `xml_federation_signing`）の新しい鍵を `Active` にし、それまでの `Active` の鍵を同じ処理の中で `Verifying` にして `expires_at` を重複期間（7 日）の後にし、200 と新旧の鍵を返し、`SigningKeyRotated` を発行する。
- 管理者が XML 鍵の準備または確認付きの切り替えを要求したとき、SigningKeys は、[事前公開の規則](separation.md#req-signingkeys-006-xml-フェデレーション鍵のローテーション中も既存の信頼関係を検証できる)に従い、200 と新旧の鍵を返す。
- クライアントが JWKS を取得したとき、SigningKeys は、`Active` の鍵と、`expires_at` を過ぎていない `Verifying` の鍵の公開鍵を返し、`Retired` と `Archived` の鍵を返さない。
- 管理者が署名鍵を一覧または取得したとき、SigningKeys は、`kid`、状態、有効期間、証明書、フィンガープリントを返し、秘密鍵の素材を返さない。
- `signing` と `xml_federation_signing` 以外の用途のローテーションを要求された場合、SigningKeys は、400 と `invalid_request` で拒否し、鍵を変えない。
- 存在しない `kid` の取得を要求された場合、SigningKeys は、404 と `key_not_found` で拒否する。
- `Active` の鍵を持たない用途とスコープの組のローテーションを要求された場合、SigningKeys は、404 と `key_not_found` で拒否し、鍵を作らない。
- 鍵の保管先を構成していない場合、SigningKeys は、ローテーションと無効化を 503 と `key_store_unavailable` で拒否する。
- **例**：EX-SIGNINGKEYS-001-01

#### REQ-SIGNINGKEYS-011 署名鍵の回転と無効化は自テナントの管理者だけが要求できる

- `admin` も `system_admin` も持たない利用者が署名鍵の一覧、取得、ローテーション、無効化を要求した場合、SigningKeys は、403 と `access_denied` で拒否し、鍵を変えず、`SigningKeyRotated` を発行しない。
- `signing-keys:read` のスコープの API アクセストークンで呼び出されたとき、SigningKeys は、署名鍵の一覧と取得だけを許可する。
- `signing-keys:write` を持たないトークンでローテーションまたは無効化を要求された場合、SigningKeys は、403 と `insufficient_scope` で拒否し、`WWW-Authenticate` に `signing-keys:write` を示し、鍵を変えない。
- **例**：EX-SIGNINGKEYS-011-01、EX-SIGNINGKEYS-011-02

### スケジューラーによる期限切れの鍵のアーカイブ

#### REQ-SIGNINGKEYS-002 猶予期間終了後の署名鍵は JWKS から除去してアーカイブする

- スケジューラーがアーカイブを実行したとき、SigningKeys は、`signing` の鍵と、`xml_federation_signing` の鍵を持つすべてのスコープの鍵のうち、`expires_at` が実行の時刻以前でまだアーカイブしていない鍵を `Archived` にし、鍵ごとに `kid`、`retiredAt`、`expiresAt`、`disposedAt` を載せた `SigningKeyArchived` を発行する。
- SigningKeys は、`Archived` の鍵素材を消さず、個別に完全に削除する経路を持たない。
- **例**：EX-SIGNINGKEYS-002-01

### System 管理者によるライフサイクルのバッチの起動

#### REQ-SIGNINGKEYS-003 ライフサイクルのバッチは周期を過ぎた鍵の集合だけを回し、不正な設定では起動しない

- `system_admin` が `idmagic-batch signing-key-lifecycle` を起動したとき、SigningKeys は、`signing` の鍵のうち `Active` の鍵が作成から `-cadence-days`（デフォルト 90 日）を過ぎた組だけをローテーションし、`-grace-days`（デフォルト 7 日）を重複期間として使う。
- `system_admin` が `idmagic-batch signing-key-lifecycle` を起動したとき、SigningKeys は、`xml_federation_signing` の鍵を持つスコープごとに、`Active` の鍵が作成から `-cadence-days` を過ぎ、`Prepared` の鍵がない集合だけに新しい鍵を `Prepared` として準備し、`SigningKeyPrepared` を発行し、有効な署名鍵を変えない。
- `Prepared` の鍵がある集合では、SigningKeys は、バッチの実行で鍵とイベントを増やさない。
- バッチを実行したとき、SigningKeys は、`xml_federation_signing` の鍵を持たないテナントとスコープに XML 鍵を作らない。
- `-grace-days` が `-cadence-days` 以上か、`-cadence-days` が 0 以下の場合、SigningKeys は、設定エラーで終了し、鍵をローテーションしない。
- **例**：EX-SIGNINGKEYS-003-01、EX-SIGNINGKEYS-003-02

### 管理者による検証用の鍵の無効化

#### REQ-SIGNINGKEYS-010 有効でない署名鍵の無効化は、鍵素材を保持して公開から除き、イベントを残す

- `Prepared`、`Verifying`、`Retired` の鍵を管理者が無効化したとき、SigningKeys は、その鍵を `Archived` にして鍵素材を保持し、直ちに JWKS とフェデレーションメタデータから除き、200 と鍵を返し、`Active` の鍵を変えない。
- 鍵の無効化で `Archived` に遷移したとき、SigningKeys は、無効化時刻を `occurredAt`、対象のテナントを `tenantId`、鍵の識別子を `kid` に載せた `SigningKeyDisabled` を一度発行する。
- `Archived` の鍵を管理者が再び無効化したとき、SigningKeys は、200 と鍵を返し、鍵とアーカイブ時刻を変えず、イベントを発行しない。
- 管理者が `Active` の鍵の無効化を要求した場合、SigningKeys は、400 と `invalid_request` で拒否し、鍵を変えず、イベントを発行しない。
- 存在しない `kid` の無効化を要求された場合、SigningKeys は、404 と `key_not_found` で拒否し、鍵を変えず、イベントを発行しない。
- **例**：EX-SIGNINGKEYS-010-01、EX-SIGNINGKEYS-010-02

## セキュリティ上の考慮

鍵の一覧と参照は `AdminKeysRead`（`admin:keys_read`）、ローテーションは `TenantKeysRotate`（`admin:keys_rotate`）、検証用の鍵の無効化は `TenantKeysDisable`（`admin:keys_disable`）を要する。
いずれも、`admin` または `system_admin` のロールを持つ、有効かつ認証済みのユーザーが、所属テナントに対して行える。

管理 API のレスポンスに秘密鍵の素材を含めることは、どの権限でもできない。
返すのは `kid`、状態、有効期間、証明書、フィンガープリントに限る。
