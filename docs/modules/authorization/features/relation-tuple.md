# 関係タプル

## 概要

この文書は、接続先の利用割当を関係タプルとして一括で書き込み、一覧する仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 組み込みの型 `idmagic_mcp_operation` の割当の一括の追加と削除、一覧、管理者への限定 |
| 行為者 | テナント管理者 |
| 扱わないもの | 割当を使う判定は[関係の判定](check.md)が、接続先の画面での割当の操作は [OAuth2 の管理](../../oauth2/features/admin-access.md#req-oauth2-119-管理者は-mcp-サーバーの画面で使えるユーザーと使えるエージェントを分けて割り当てる)が扱う |

## モデル

割当は、接続先の登録 ID（`resource_id`）、段階（`use_read`、`use_reversible`、`use_all`）、主体の組である。
主体は個別の `user`、`agent`、`wag_policy` か、Group の成員（`group#member`）である。
割当はテナントの中で一意な組であり、同じ組の再書き込みは冪等である。
組み込みの型以外の関係タプルは書き込めない。

## 操作

### 管理者による割当の書き込み

#### REQ-AUTHORIZATION-002 関係タプルの書き込みは組み込みの割当の形に適合するものだけを一括で適用する

- 管理者が追加と削除の差分を書き込んだとき、AccessControl は、差分を一つのトランザクションで適用し、書き込み後の整合トークンを返す。
- 1 件以上の組を追加する差分を書き込んだとき、AccessControl は、件数と整合トークンを載せた `RelationTupleWritten` を発行する。
- 1 件以上の組を削除する差分を書き込んだとき、AccessControl は、件数と整合トークンを載せた `RelationTupleDeleted` を発行する。
- 既に存在する組の追加を受けたとき、AccessControl は、その組を重複させずに成功を返す。
- 管理者が割当を書き込むか一覧したとき、AccessControl は、要求の本文の識別子によらず、呼び出し元のテナントで解決した `tenant_id` の割当だけを読み書きする。
- 組み込みの型 `idmagic_mcp_operation` でないか、段階が `use_read`、`use_reversible`、`use_all` のどれでもないか、主体が個別の `user`、`agent`、`wag_policy` か `group#member` でない組か、追加と削除の両方に現れる組を含む差分を受けた場合、AccessControl は、422 と `relation_tuple_invalid` で拒否し、1 件も適用しない。
- **例**：EX-AUTHORIZATION-002-01、EX-AUTHORIZATION-002-02、EX-AUTHORIZATION-002-04

### 管理者によるオブジェクトの削除

#### REQ-AUTHORIZATION-008 オブジェクトの削除はその両側の関係タプルを取り除く (superseded by REQ-AUTHORIZATION-002)

オブジェクト単位の削除をなくし、割当の取消は差分の削除だけで行う。

### 管理者による割当の一覧

#### REQ-AUTHORIZATION-012 関係タプルの一覧はキーセットカーソルでページングし、続きの有無を隠さない

- 管理者が割当を一覧するとき、AccessControl は、接続先、段階、主体の条件に合う割当を構成要素の辞書順のキーセットページングで、`limit`（デフォルト 50 件、最大 200 件）件まで返し、前後のページを `Link` レスポンスヘッダーの署名付きカーソルで辿らせる。
- 発行時とテナントか絞り込み条件が異なるカーソルを受けた場合、AccessControl は、400 と `invalid_request` で拒否する。

### 管理者への限定

#### REQ-AUTHORIZATION-020 接続先の利用割当の書き込み、一覧、確認は管理者に限られる

- `admin` のロールを持たない利用者が割当の書き込み、一覧、確認を要求した場合、AccessControl は、403 と `access_denied` で拒否し、割当を書き込まない。
- API アクセストークンでこのモジュールの管理 API を要求された場合、AccessControl は、トークンのスコープによらず 403 と `insufficient_scope` で拒否する。
- **例**：EX-AUTHORIZATION-020-01、EX-AUTHORIZATION-020-02
- **判断**：理由は[管理 API を対話のセッションに限る](../decisions.md#管理-api-を対話のセッションに限る)。

### 管理コンソールでの Agent の直接付与

#### REQ-AUTHORIZATION-014 管理コンソールは対象と Agent の選択から直接のアクセス権を管理する (superseded by REQ-OAUTH2-119)

対象と Agent を選ぶ直接付与の画面は、接続先の画面で主体へ段階を割り当てる操作に置き換えた。

### 管理コンソールでの接続先と操作の割当

#### REQ-AUTHORIZATION-017 管理コンソールは接続先と操作の選択から利用割当を管理する (superseded by REQ-OAUTH2-119)

Agent ごとに操作を選ぶ割当の画面は、接続先の画面で主体へ段階を割り当てる操作に置き換えた。

#### REQ-AUTHORIZATION-019 管理コンソールは接続先の操作を利用者、Group と WAG 発行ポリシーへ割り当てる (superseded by REQ-OAUTH2-119)

操作ごとの割当と対象の範囲は、接続先の画面で主体へ段階を割り当てる操作に置き換えた。

## セキュリティ上の考慮

割当の読み書きは、常に呼び出し元のテナントで解決した `tenant_id` に閉じる。
要求の本文が別のテナントの識別子を含んでいても、それが書き込みの対象のテナントを変えることはない。
