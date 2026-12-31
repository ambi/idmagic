# ApplicationCatalog の管理 API の構成

## 管理 API とポータル

管理 API は認証と認可を通し、状態の更新を担当するモジュールの公開操作を呼ぶ。
ポータルの一覧、カテゴリ、並び順は Application の状態から作る。
フェデレーションの開始時は、各プロトコルが Application の割り当てとポリシーを確かめる。
[Microsoft Entra ID の登録](../application/features/catalog.md#管理者による-microsoft-entra-id-のアプリケーションの登録)では、選択した初期割り当てと現在の連携ドメインを Application へ渡す。

## 状態の更新と表示の変換

同一トランザクションの関連付けは Application の保存実装と各プロトコルの linker が担当し、Catalog の分離で確定の境界を増やさない。
OIDC アプリケーションの基本情報と OIDC 設定の一度の更新は、Catalog が編成し、[Application が開始するトランザクション](../application/data.md#oidc-アプリケーションの更新の原子性)に OAuth2 が参加する。
作成は、Catalog が Application の開始するトランザクションに各プロトコルの登録と使用量を参加させ、クライアントのシークレットを含めて一度に確定する。
削除も Application の確定境界へ渡し、PostgreSQL では所有者が公開する Tx 操作と使用量を同じトランザクションへ接続する。
Catalog が Application の削除後にプロトコル設定を別に確定する処理は持たない。

OIDC 管理では OAuth2 の公開管理操作とその入力、結果とエラーを直接利用する。
管理用の表示は HTTP の非公開の型へ写し、所有者の保存型をそのままシリアライズしない。
資格情報の状態は OAuth2 の判定を使い、表示へ渡すのは識別子、作成時刻、期限、失効時刻と状態だけである。

SAML と WS-Fed の設定も、Saml の `ServiceProviderAdministration` と WsFederation の `RelyingPartyAdministration` で作成、更新、関連付け、削除する。
デフォルト値、署名の設定と値の検査は各所有者が保ち、Catalog は所有者の保存型を組み立てず、Repository と直接の SQL を持たない。

統合テンプレートのカタログは、Catalog がバイナリに埋め込むテナントによらない静的なデータで、状態を持たない。
テンプレートからの作成は、テンプレートを Saml の作成入力へ展開し、以後は汎用の作成と同じ経路を通る。 [統合テンプレートからの作成](../application/features/catalog.md#管理者による統合テンプレートからのアプリケーションの作成)
