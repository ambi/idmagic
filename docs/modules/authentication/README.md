# Authentication

## 責務と境界

エンドユーザーの資格情報の検証、MFA、ログインセッション、ステップアップ認証、パスワードの変更とリセット、アカウントの復旧、ログインの時点のフェデレーション、認証のイベントを扱う。
このモジュールが扱うのは、プリンシパルが本人であることをどう確かめ、確かめた結果をどうセッションとして保つかである。
ACR と AMR の解釈は Authentication が担い、SignInPolicy の入力となる認証事実へ変換する。
条件の定義と評価は SignInPolicy に任せる。
認証後の認可継続は、このモジュールが所有する `PendingAuthorizations` の契約で要求する。
既知の不在や無効な認可要求は `AuthorizationUnavailableError` として区別し、それ以外の障害では直接ログインへ切り替えず認証を止める。
パスワードのデフォルト値は Tenancy の公開する定義を使い、設定の上書きの解決とパスワードの検証は Authentication が担う。
Directory Connector の取り込み元が委譲を有効にした User では、Sourcing が公開する照合操作を使う。
配送と LDAP の表現を認証へ持ち込まず、本人の変更と再設定も委譲の切り替えと共通の排他でローカルの資格情報の追加を防ぐ。
Kerberos の利用者 SID による対応付けは、Sourcing が所有する Connector の対応を組み立て地点から渡された検索操作で解決する。
チケットの検証と User の有効性の判定は Authentication が担う。

User の完全削除を編成する IdManagement には、パスワード履歴、TOTP、信頼済み端末、WebAuthn、復旧コード、リスクのあるサインインの記録と直前の位置を既存順に削除する一操作を提供する。
各保存先で確定し、途中のエラーを呼び出し側へ返すため、一つのトランザクションを意味しない。
初回のパスワードのポリシー解決と検証、本人の再認証と認証エラーの表示もこのモジュールが担当する。
CSV には呼び出し側の Tx に束縛した履歴 writer を渡し、保存形式を利用側へ渡さない。

主体のライフサイクルは [IdManagement](../identity-management/README.md) が管理する。
認証の結果を [OAuth2](../oauth2/README.md) や、ブラウザーで連携を始める各プロトコルへ渡す。

## 認証の経路

利用者としてサインインできる経路は、次の表がすべてである。
経路を増減する変更は、同じ変更でこの表を直す。
どの経路も、無効な User の拒否、サインインポリシーの評価、認証イベントの記録を共通に通る。

| 経路 | 確かめるもの | セッションの強度 | 総当たりへの対策 |
| --- | --- | --- | --- |
| [パスワード](features/sign-in.md) | ローカルのパスワードか、[Directory Connector へ委譲](../sourcing/README.md)した照合 | `urn:idmagic:acr:pwd` | 識別子と IP ごとの流量の制限 |
| [統合 Windows 認証](features/negotiate.md) | Kerberos のチケット | `urn:idmagic:acr:pwd` | 秘密を入力しないので当たらない |
| [外部 IdP](features/federation.md) | OIDC か SAML のアサーション | `urn:idmagic:acr:pwd`。上流が何を確かめたかによらず、最も弱い強度とみなす | 上流の IdP が担う |
| 第二要素（[TOTP](features/totp.md)、[WebAuthn](features/webauthn.md)、[復旧コード](features/recovery.md)、[信頼済みデバイス](features/trusted-device.md)） | 上のどれかで始めたセッションに足す要素 | `urn:idmagic:acr:mfa` | 利用者ごとの試行回数の制限（REQ-AUTHENTICATION-060。WebAuthn と信頼済みデバイスを除く）。一度受け付けたコードの拒否 |

- メール、SMS、電話を認証の要素にしない。メールはパスワードの再設定のリンクを送るだけに使い、再設定した後もサインインと第二要素が要る。
- 秘密の質問とパスワードのヒントを設けない。
- パスワードは、受け取った文字列のまま照合する。空白を除かず、大文字と小文字を変えず、長い値を切り詰めずに拒否する。
- 製品はデフォルトの利用者を作らない。既知のパスワードを持つ利用者を作るのは開発とテストのプロファイルだけで、本番の環境ではそのプロファイルを拒否する（[Seeding](../seeding/README.md)）。
- 第二要素をすべて失った利用者は、管理者に認証器のリセットを頼む。管理者は、初めに登録を許可したときと同じ組織の手順で本人を確かめてから、一回限りの登録の許可を渡す。
- 有効期限を過ぎたパスワードでもサインインでき、その場で新しいパスワードを求めるので、期限の前の通知は送らない。期限が切れて締め出される認証の要素はない。

## 機能一覧

| 機能群 | 機能 | 内容 |
| --- | --- | --- |
| ログインとセッション | [ログイン](features/sign-in.md) | パスワードによるログイン、ログインの流量の制限、無効なユーザーの拒否、ブラウザーの初期化 |
| ログインとセッション | [Kerberos による無音サインイン](features/negotiate.md) | keytab での直接検証、社内だけの自動チャレンジと明示的な対応または AD の SID による対応 |
| ログインとセッション | [ログインセッション](features/session.md) | セッションの保存、一覧、失効、サインアウト |
| ログインとセッション | [外部 IdP との連携](features/federation.md) | 上流の IdP との接続、外部 subject の関連付け、JIT |
| ログインとセッション | [サインインのリスク](features/sign-in-risk.md) | 一次認証の時点のリスクの算出、見慣れたサインインの性質の記録、管理者によるリスクのあるサインインの確認 |
| ログインとセッション | [IP の情報](features/ip-intelligence.md) | 運用者が置いたファイルからの国、ASN、位置、匿名性の検索、イベントの国コード、データの帰属の表示 |
| ログインとセッション | [利用者のリスク](features/user-risk.md) | 漏洩したパスワードの検出、利用者のリスクの記録と解消、管理者による参照と解除 |
| 認証の要素 | [パスワード](features/password.md) | パスワードのポリシー、変更、有効期限、リセット |
| 認証の要素 | [多要素認証](features/mfa.md) | 第二要素を求める条件、MFA の強制と登録、認証器のリセット |
| 認証の要素 | [TOTP](features/totp.md) | TOTP の要素の登録、照合、解除 |
| 認証の要素 | [WebAuthn](features/webauthn.md) | WebAuthn による第二要素とステップアップ認証 |
| 認証の要素 | [復旧コード](features/recovery.md) | 復旧コードによる第二要素 |
| 認証の要素 | [信頼済みデバイス](features/trusted-device.md) | 記憶したブラウザーによる第二要素の省略 |
| 本人の操作 | [アカウントポータル](features/account-portal.md) | 本人の範囲に閉じたセルフサービス API と、機微な操作のステップアップ認証 |
| 本人の操作 | [セキュリティ通知](features/security-notification.md) | アカウントのセキュリティの上の変化の通知 |
| 本人の操作 | [サインイン履歴](features/sign-in-activity.md) | 本人によるサインイン履歴の参照 |
| 本人の操作 | [認証イベントの保持](observability.md#相関と保持) | 認証の記録を保持し、期限を過ぎた記録を削除する |

ログイン、アカウントポータル、サインイン履歴は機能スライスを持たず、モジュールのルートの `usecases`、`handlers_http`、`deps_http` が実装する。ルートの層は、ブラウザー向けの認証 API、セルフサービス API、管理 API を組み立てる。

## 文書

このモジュールが担当する SLO とキャパシティ要件は、[品質要件の割り当て](../../design/architecture/logical.md#品質要件の割り当て)から担当機能、設計、検証へ参照する。

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [アカウントポータル](features/account-portal.md#概要)、[Authentication のページ](pages/README.md) | セルフサービス API の境界と、認証が主担当となるページの表示内容、状態と操作フロー |
| データ設計 | [Authentication のデータ](data.md#集約)、[認証のイベントの相関と保持](observability.md#相関と保持) | Aggregate とその関係。各 Aggregate の保存は各機能の設計が、認証のイベントの保存はオブザーバビリティ設計が扱う |
| 信頼性設計 | [認証状態の障害](reliability.md#認証状態の障害) | 一時的な認証状態の保存先に到達できないときの処理 |
| オブザーバビリティ設計 | [Authentication のオブザーバビリティ](observability.md#認証のイベントの記録) | 認証のイベントの個別の記録と 5 分の集計、相関、種別ごとの保持期間 |

| 文書 | 内容 |
| --- | --- |
| [Authentication の用語集](glossary.md) | このモジュールでの語義 |
| [Authentication の標準仕様](standards.md) | 採用する外部標準仕様 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
