# 構成の書き出し

## 概要

この文書は、`SeedOperator` がテナントの Application と連携先を、`configuration` のプロファイルのマニフェスト（構成マニフェスト）として書き出す仕様である。
書き出したマニフェストは、[seed の計画と適用](seed-run.md)で別の環境のテナントへ適用する。

| 項目 | 内容 |
| --- | --- |
| 責務 | テナントの Application と連携先の読み取り、構成マニフェストへの変換、表せない構成の報告 |
| 行為者 | `SeedOperator`（プロセスを起動できる運用者または自動化主体） |
| 扱わないもの | 適用は [seed の計画と適用](seed-run.md)が扱う。Application と連携先の記録の正は Application、OAuth2、SAML、WS-Federation の各モジュールが持つ |

## モデル

構成マニフェストの各要素は、一つの Application と、その連携先（OIDC クライアント、SAML SP、WS-Federation RP のどれか一つ。`weblink` には連携先がない）を表す。
連携先の項目は、所有モジュールの構成の項目から、作成時刻、更新時刻、テナント、Application の ID、シークレットのハッシュ、ファーストパーティーの印を除いたものである。
マニフェストの項目の名前は Seeding が定め、所有モジュールの型の名前に従わない。

| 値 | 内容 |
| --- | --- |
| `SeedExportReport` | 書き出した Application の件数と、書き出さなかった構成の論理キーと理由の列。シークレットを含まない |

- **判断**：書き出しの入口を管理 API に置かない理由は、[seed の計画と適用に HTTP のエンドポイントを設けない](../decisions.md#seed-の計画と適用に-http-のエンドポイントを設けない)と同じである。書き出しは読み取りだけだが、テナントの構成をまとめて取り出せる。

## 操作

### 運用者による構成の書き出し

#### REQ-SEEDING-014 構成の書き出しは、テナントの Application と連携先を安定した順の構成マニフェストにする

- `SeedOperator` が realm を指定して構成の書き出しを要求したとき、Seeding は、そのテナントの Application と連携先を `configuration` のプロファイルのマニフェストとして出力し、永続状態を変えない。
- 構成を書き出すとき、Seeding は、要素を Application の ID の昇順に並べ、配列の項目を所有モジュールが保存した順のまま書く。
- 構成を書き出すとき、Seeding は、書き出し元のテナントの ID と realm をマニフェストの `source` に書く。
- 存在しない realm を指定された場合、Seeding は、`SeedRejectedError` で拒否し、マニフェストを出力しない。
- **判断**：同じ構成から同じマニフェストを作り、二つの書き出しの差分を構成の差分として読めるようにする。

#### REQ-SEEDING-015 構成の書き出しは、シークレットの値を書かず、表せない構成を報告する

- `client_secret_basic` または `client_secret_post` で認証するクライアントを書き出すとき、Seeding は、シークレットの値とハッシュを書かず、`file` の提供元の `clients/<client_id>` を指すバージョン `v1` の参照を書く。
- 次の表の構成を書き出すとき、Seeding は、その構成をマニフェストに含めず、論理キーと理由を `SeedExportReport` に載せる。

| 構成 | 理由 |
| --- | --- |
| 無効の Application | 適用が有効の状態でだけ作るため |
| Microsoft 365 の Application | 連携先が通常の RP として保存されず、専用の作成経路を持つため |
| デフォルト以外の IdP プロファイルを使う SAML SP の Application | IdP プロファイルを書き出さないため |
| UsernameToken の代替サインイン名を設定した WS-Federation RP の Application | Directory Connector と属性スキーマを書き出さないため |
| `spiffe_jwt` または `federated_jwt` で認証するクライアントの Application | WorkloadIdentity の信頼設定と関連付けを書き出さないため |
| 連携先が見つからない Application | 連携先の構成を表せないため |
| ファーストパーティーのクライアントの Application | `bootstrap` のプロファイルが作るため |
| CIMD の URL を許可した Application | 構成マニフェストで CIMD の許可を表せないため |
| 段階のクレームを公開する接続先を選んだ OIDC の Application | MCP リソースサーバーの登録を書き出さないため |
| Application のアイコンとカテゴリー | アイコンとカテゴリーを書き出さないため。Application の残りの構成は書き出す |
| Application に属さないクライアント、SAML SP、WS-Federation RP | Application と連携先の組として表せないため |

- **判断**：表せない構成を黙って落とすと、適用先で構成が欠けたことに気づけない。マニフェストには適用できる構成だけを書き、欠けた構成は報告で示す。

## セキュリティ上の考慮

書き出しはテナントの構成を読むだけで、書き込まない。
実行できるのはプロセスを起動できる運用者と自動化主体だけで、テナント管理者やアプリケーションのトークンからは到達できない。

書き出したマニフェストは、リダイレクト URI、証明書、公開鍵、クレームの規則を含む。
シークレットの値とハッシュは含まないので、マニフェストをリポジトリに置いてレビューできる。
適用先では、運用者が `file` の提供元のシークレットのルートの配下にクライアントシークレットを置く。
