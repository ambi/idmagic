# Sourcing

## 責務と境界

外部の権威ある取り込み元から IdMagic へアイデンティティを取り込む。
情報の正は外部にあり、その属性と操作を IdManagement の User と Group へ対応付け、作成と更新は IdManagement の公開操作へ渡す。
Directory Connector へのパスワード照合の配送も所有し、取り込み元の対応と委譲の設定から照合先を選ぶ。
ログインの成否、試行の制限とセッションの作成は Authentication に残し、組み立て地点が必要な操作だけを結ぶ。
外部の User の削除を内部の論理削除へ対応付ける規則、取り込み元との関連付け、外部 ID との相関と取り込みの進捗は Sourcing が所有する。
AD の利用者 SID は Connector の対応に保存し、認証用には指定された Active な Connector で一意に対応する User ID の検索を公開する。

サーバー内の取り込み経路は、永続的な関連付けを持つ外部の権威があるかどうかで、このモジュールの担当を判断する。
別々に配布される実行単位の配置は、先に[モジュールをサービスへ分けない判断とその例外](../../design/architecture/decisions.md#adr-arch-002)で判断する。
利用者の閉域で動く Connector の実行環境、LDAP の読み取りと属性の対応付けは、サーバー側の取り込みを担当する Sourcing から分け、[DirectoryConnector](../directory-connector/README.md) が担当する。

取り込んだ User と Group は [IdManagement](../identity-management/README.md) の操作で更新する。
外部への送り出しは [Provisioning](../provisioning/README.md) が担当する。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [SCIM による取り込み](features/scim.md) | 外部の IdP からの SCIM 2.0 による User と Group の同期 |
| [Directory Connector による取り込み](features/directory.md) | 閉域の AD と LDAP を取り込み元とする Directory Connector の登録、その呼び出しの認証、差分のバッチによる User の取り込み |
## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [標準仕様](standards.md#system-for-cross-domain-identity-management-core-schema)、[Sourcing のページ](pages/README.md#ディレクトリ連携) | SCIM のエンドポイントの形は標準仕様と TypeSpec が定める。ディレクトリ接続を扱うページはページ設計に示す |
| データ設計 | [Sourcing のデータ](data.md#集約) | Aggregate とその関係。テーブルの定義はスキーマファイルが扱う |
| セキュリティ設計 | [SCIM による取り込み](features/scim.md#セキュリティ上の考慮)、[Sourcing のセキュリティ](security.md#パースの境界のファズテスト) | トークンによるテナントの束縛はSCIM による取り込みのセキュリティ上の考慮の節が、パースの境界のファズテストは Sourcing のセキュリティが扱う |
| 信頼性設計 | [SCIM による取り込みの設計](features/scim.md#信頼性) | 作成と対応表の確定、既存の所属変更の補償を扱う |

| 文書 | 内容 |
| --- | --- |
| [Sourcing の用語集](glossary.md) | このモジュールでの語義 |
| [Sourcing の標準仕様](standards.md) | 採用する外部標準仕様 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
| [リスク](risks.md) | 既知の欠陥、技術的負債、受容したリスク |
