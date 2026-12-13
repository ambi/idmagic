# WsFederation のプロトコル設計

## フェデレーションメタデータ

WsFederation が公開する `federationmetadata.xml` と MEX は、パッシブサインインと能動的な STS の両方の利用者が使う。

各テナントの `/{realm}/federationmetadata/2007-06/federationmetadata.xml` で AD FS 互換の `federationmetadata.xml` を公開し、テナントの発行者（デフォルトテナントでは `/realms/default`）を entityID として広告する。
WS-Fed の RP と Microsoft Entra のドメインフェデレーションは、別の導入手順を使わずに、発行者、エンドポイント、署名証明書を検出できる。

| 要素 | 広告する内容 |
| --- | --- |
| `RoleDescriptor` | `SecurityTokenServiceType` と `ApplicationServiceType` の二つ |
| エンドポイント | `PassiveRequestorEndpoint`、`SecurityTokenServiceEndpoint`、`MetadataEndpoint` |
| `KeyDescriptor` | 役割ごとに、現在有効な署名証明書と、有効期限内の検証用の証明書 |

署名証明書は、OAuth と OIDC の JWK の形を再利用せず、WS-* が本来使う X.509 の形で公開する。
鍵の用途、ローテーション、重なりは `SigningKeys` の責務のままであり、メタデータは WS-* の利用者がすでに期待するものを広告すれば足りるからである。
有効期限内の検証用の証明書も広告するので、RP は計画されたローテーションの前後でも検証を続けられる。

`/{realm}/trust/mex` は、能動的な STS の探索として、`usernamemixed` のエンドポイントと、UsernameToken を必須とするその方針を公開する。
MEX は WSDL の方針、束縛、ポートで構成し、MSAL のようなクライアントが方針から束縛、束縛からポートをたどってエンドポイントを選べる形にする。

| 要素 | 内容 |
| --- | --- |
| 方針（`wsp:Policy`） | TLS の `TransportBinding` と、WS-SecurityPolicy 2005/07 の `SignedSupportingTokens` の `UsernameToken`（`WssUsernameToken10`） |
| 束縛（`wsdl:binding`） | 方針を `wsp:PolicyReference` で参照し、SOAP 1.2 の HTTP の転送と、WS-Trust 1.3 の Issue の `soapAction`（`.../200512/RST/Issue`）を持つ |
| ポート（`wsdl:port`） | 束縛を参照し、`soap12:address` と `wsa:EndpointReference` に `usernamemixed` の URL を持つ |

RST と RSTR のやり取り自体は、メタデータの一部ではない。

## Entra の設定を確定する境界

Microsoft Entra ID のアプリ登録は組み立て地点が接続した Application の操作と固定した RP で確定する。
最後のドメインの解除では、WsFederation が切り戻しと削除対象を確認し、Application の削除と同じトランザクションで実行する。

## WS-Trust の再送検知

`ports.MessageIDReplayStore` は WS-Trust が要求する境界である。
組み立て地点はクライアント assertion 用と同じ保存先を渡し、`wstrust:` の名前空間と有効期間は WsFederation が決める。
