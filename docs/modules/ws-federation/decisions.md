# WsFederation の重要な設計判断

この文書は、WsFederation の設計判断のうち、代替案を比べたものと、見直す条件が要るものを扱う。
一つの要件やモデルだけを正当化する判断は、機能仕様のその要件またはモデルの判断の欄に置く。

| ID | 判断 |
| --- | --- |
| [ADR-WS-FEDERATION-001](#adr-ws-federation-001) | WS-Trust の能動的な対応を usernamemixed の Issue だけに絞る |
| [ADR-WS-FEDERATION-002](#adr-ws-federation-002) | パッシブの統合 Windows 認証を Authentication へ委ねる |
| [ADR-WS-FEDERATION-003](#adr-ws-federation-003) | Entra のドメインフェデレーションを専用の定型設定として扱う |
| [ADR-WS-FEDERATION-004](#adr-ws-federation-004) | Entra のドメインフェデレーションを SAML 2.0 で構成させない |
| [ADR-WS-FEDERATION-005](#adr-ws-federation-005) | フェデレーションメタデータの公開とクレームの対応付けの担当を分ける |
| [ADR-WS-FEDERATION-006](#adr-ws-federation-006) | Entra のドメインの解除をレルム探索で確かめる |

<a id="adr-ws-federation-001"></a>

## WS-Trust の能動的な対応を usernamemixed の Issue だけに絞る

### 背景

SOAP、WS-Security、WS-Addressing、SAML の署名は相互に関係する。
対応するバインディングを増やすほど、再送や XML 署名の包み替えへの攻撃面が広がる。
能動的な WS-Trust を使うのは、主に Microsoft 365 型のリッチクライアントである。
Microsoft Entra hybrid join の端末は、コンピューターアカウントの Kerberos で `windowstransport` を呼ぶ。
Microsoft は `windowstransport` を社内向けの入口にだけ置き、社外へ公開してはならないと求める（[Microsoft Entra hybrid join の計画](https://learn.microsoft.com/en-us/entra/identity/devices/hybrid-join-plan)）。

### 決定

能動的な WS-Trust の対応範囲は、`/trust/usernamemixed` の WS-Trust 1.3 の `Issue` だけに絞る。
`Validate`、`Renew`、`Cancel` と、Kerberos と IWA の `windowstransport` は実装しない。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| WS-Trust の操作とバインディングを広く実装する | 汎用的な WS-Trust のクライアントと相互運用できる | 束縛を広く覆うほど、再送と XML の包み替えへの攻撃面が実質的に広がる | 対象のクライアントが使わない経路のために攻撃面を広げる |
| `windowstransport` を実装し、テナントの社内の出口 IP だけから受ける | Hybrid Join の端末を、Entra Connect の同期を待たずに登録できる | インターネット上の入口になり、社内向けにだけ置けという Microsoft の要求に従えない。端末の登録のクライアントがインターネット上のホストへ Kerberos の資格情報を自動で送るかも確かめられない | 要求に従えず、sync join という文書化された代替がある |

### 結果と再検討の条件

リッチクライアントのサインインに要る経路だけを、フェイルクローズで検証すれば足りる。
その代わり、WS-Trust の Kerberos による統合認証と、フェデレーションによる Hybrid Join の即時の登録は使えない。
Hybrid Join の端末は、即時の登録に失敗した後、Entra Connect がコンピューターを同期すると登録を終える（Windows 10 1803 以降。[Configure Microsoft Entra hybrid join](https://learn.microsoft.com/en-us/entra/identity/devices/how-to-hybrid-join) の Federation caveats）。
社内に置く入口を IdMagic が持つようになるか、Microsoft が `windowstransport` を社外に置くことを認めた場合に見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-WSFEDERATION-004 | [WS-Trust の能動的 STS](features/active-sts.md) |
| REQ-WSFEDERATION-005 | [WS-Trust の能動的 STS](features/active-sts.md) |

<a id="adr-ws-federation-002"></a>

## パッシブの統合 Windows 認証を Authentication へ委ねる

### 背景

WS-Fed の RP は `wauth` で統合 Windows 認証を要求する。
同じ本人確認を idmagic の通常ログインからも使うため、チケットの検証と鍵の管理には一つの所有者が必要である。

### 決定

WS-Fed は RP と返信先を検証した後、Authentication の公開操作で Negotiate を試す。
Authentication が鍵、対応付け、再送拒否、サインインポリシーとセッションを所有し、WS-Fed は認証済みの AMR `wia` を Kerberos の Assertion へ変換する。
チケットがない未認証の端末は通常ログインへ送り、別方式の認証だけで `wauth` を満たすことはない。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| WS-Fed が直接 keytab とチケットを検証する | WS-Fed の内側だけで完結する | 通常ログインと再送拒否、ポリシー、セッションの処理が重複する | 本人確認の所有者をプロトコルごとに増やす |
| プロキシが利用者名をヘッダーで通知する | API に Kerberos の鍵をデプロイせずに済む | プロキシとの認証とヘッダーの信頼契約を別に管理する | 今回の直接 SPNEGO と混在させず、検証したチケットを唯一の入力にする |

### 結果と再検討の条件

既存のパッシブの要求、クレームと署名の経路を維持し、本人確認だけを共通の所有者へ委ねる。
認証の提供方式を変える必要が生じた場合は、[Authentication の判断](../authentication/decisions.md)と合わせて見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-WSFEDERATION-002 | [パッシブサインイン](features/passive-sign-in.md) |
| REQ-AUTHENTICATION-042 | [Kerberos による無音サインイン](../authentication/features/negotiate.md) |

<a id="adr-ws-federation-003"></a>

## Entra のドメインフェデレーションを専用の定型設定として扱う

### 背景

Microsoft Entra のドメインフェデレーションは、UPN と ImmutableID のクレームを特定の形で求める。
手書きのクレームの設定を誤ると、Entra 側では原因を特定しにくい障害として現れる。

### 決定

Entra のドメインフェデレーションは、汎用の RP の設定ではなく、専用の定型設定（`EntraFederationProfile`）として扱う。
必須のクレームは定型設定で固定する。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| 汎用の RP の設定とクレームのポリシーで書いてもらう | 専用の設定と画面が要らない | クレームの設定の JSON を手書きすることになる。設定の時点で sourceAnchor の安定性や一意性を保証できない | 誤りが Entra 側の原因の分かりにくい障害として現れる |

### 結果と再検討の条件

管理者は、ドメイン、IssuerUri、sourceAnchor の属性を指定するだけで、Entra との信頼関係を作れる。
Entra はどのドメインとテナントでも同じ realm を送るので、定型設定は Microsoft Entra ID の Application ごとの RP に一つの Entra のテナントの複数のドメインを持ち、要求を受けたアプリのエンドポイントで RP を、利用者の UPN のドメインで発行者の IssuerUri を選ぶ。
sourceAnchor の属性を、重ならず本人が書き換えられない属性に限り、設定の時点でフェデレーションするドメインの利用者の欠けた値と使えない値を拒否できる。
その代わり、Entra が求めるクレームが変わったら、定型設定のコードを変える。
Entra 以外にも定型設定が要る RP が増えた場合に、定型設定の一般化を検討する。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-WSFEDERATION-001 | [RP と Entra フェデレーションの管理](features/relying-party.md) |

<a id="adr-ws-federation-004"></a>

## Entra のドメインフェデレーションを SAML 2.0 で構成させない

### 背景

Entra のドメインフェデレーションは、`preferredAuthenticationProtocol` に `wsFed` と `saml` を受け付ける。
Microsoft の [SAML 2.0 IdP の文書](https://learn.microsoft.com/en-us/entra/identity/hybrid/connect/how-to-connect-fed-saml-idp)によれば、SAML 2.0 の構成で使えるのは Web のクライアントと、ECP の拡張を置いた基本認証のメールクライアントだけである。
Exchange Online の基本認証は廃止済みで、WS-Trust の能動的な要求は SAML 2.0 の構成では使われない。
同じ文書は、Assertion の署名に `rsa-sha1` と `sha1` だけを求める。

### 決定

Entra のドメインフェデレーションは、WS-Federation と WS-Trust だけで構成する。
管理画面の Microsoft Entra ID の連携の節は、SAML 2.0 を提供しない理由を一文で示す。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| アプリごとに WS-Federation と SAML 2.0 を選ばせる | PingFederate や Shibboleth と同じ構成の手順を使える | 使えるクライアントが WS-Federation と WS-Trust の部分集合になる。Entra のためだけに SHA-1 の署名を発行する | 選んでも得るものがなく、弱い構成を選ぶ余地だけが増える。両方を実装する Okta も WS-Federation だけを提供する |

### 結果と再検討の条件

管理者がプロトコルを選ぶ必要はなく、`XmlFederationSigning` の鍵の署名の方式を Entra のために弱めない。
Microsoft が SAML 2.0 の構成で SHA-256 の署名と、ブラウザー以外のクライアントへの対応を文書で示した場合に再検討する。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-WSFEDERATION-001 | [RP と Entra フェデレーションの管理](features/relying-party.md) |

<a id="adr-ws-federation-005"></a>

## フェデレーションメタデータの公開とクレームの対応付けの担当を分ける

### 背景

WS-Fed の RP は、メタデータから発行者、エンドポイント、署名証明書を得て、トークンのクレームで利用者を識別する。
同じクレームの公開ポリシーを、WS-Fed、WS-Trust、SAML で使う。

### 決定

`WsFederation` が Discovery の情報（発行者、エンドポイント、署名証明書）を公開し、`ClaimMapping` が WS-Fed、WS-Trust、SAML に共通するクレームの公開ポリシーを担う。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| このモジュールが WS-Fed のクレームの規則を持つ | WS-Fed に特有の規則を書きやすい | SAML と同じ公開ポリシーを二重に持つ | プロトコルごとに非公開の属性が漏れる形を作れる |

### 結果と再検討の条件

クレームの公開の下限は、どのプロトコルでも同じ経路で検査される。
その代わり、WS-Fed に特有のクレームの整形（Entra の ImmutableID など）は、このモジュールが `ClaimMapping` の前段で行う。
WS-Fed にだけ必要なクレームの規則が増え、前段の整形で表せなくなった場合に見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-WSFEDERATION-002 | [パッシブサインイン](features/passive-sign-in.md) |
| REQ-WSFEDERATION-004 | [WS-Trust の能動的 STS](features/active-sts.md) |

<a id="adr-ws-federation-006"></a>

## Entra のドメインの解除をレルム探索で確かめる

### 背景

Entra のドメインの信頼を IdMagic 側だけで外すと、Entra はそのドメインの利用者を IdMagic へ送り続け、IdMagic は発行を拒否するので、そのドメインの全員がサインインできなくなる。
この事故は利用者が締め出されるまで IdMagic からも管理者からも見えない。
IdMagic は Graph のクライアントを持たず、Entra の状態を自分では読めない。

### 決定

解除の時点で、Microsoft のサインインの画面が使う公開のレルム探索（`getuserrealm.srf`）にドメインを問い合わせ、`Managed` か、IdMagic を指さない `Federated` のときだけ解除する。
探索で確かめられないときは、管理者が取り込んだ読み戻しの観測記録を代わりの根拠にする。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| 確認のダイアログだけで外す | 手順が最も少ない | Entra の戻し忘れを防げない | 事故が見えないまま全員を締め出す |
| 読み戻しの観測記録だけを根拠にする | 公式の Graph の値を使う | 管理者にスクリプトの実行とファイルの受け渡しを求める。観測は管理者の申告である（THREAT-104） | Ping より手間が増える |
| IdMagic が Graph で確かめる | 公式の API で確かめられる | Entra のテナントへの接続、同意、資格情報が要る | Graph のクライアントを導入する作業と合わせて検討する（[#78](https://github.com/ambi/idmagic/issues/78)） |

### 結果と再検討の条件

管理者は Entra を戻した後、画面で解除を押すだけでよい。
探索はサインインの画面が実際に使う送り先なので、Graph の構成の値より直接に「まだ IdMagic へ送るか」に答える。
その代わり、Microsoft の公式の文書にないエンドポイントに依存する。
`Unknown` やほかの値、失敗は解除の根拠にせず、観測記録へ戻るので、応答が変わっても解除を許す方向に倒れない。
探索が使えなくなった場合か、IdMagic が Graph のクライアントを持った場合に、根拠を Graph の読み取りへ移すことを検討する。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-WSFEDERATION-001 | [RP と Entra フェデレーションの管理](features/relying-party.md) |
