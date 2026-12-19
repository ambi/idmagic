# Sourcing の設計判断

この文書は、Sourcing の設計判断のうち、代替案を比べたものと、見直す条件が要るものを扱う。
一つの要件やモデルだけを正当化する判断は、機能仕様のその要件またはモデルの判断の欄に置く。

| ID | 判断 |
| --- | --- |
| [ADR-SOURCING-001](#adr-sourcing-001) | SCIM の User の削除を論理削除へ統合する |
| [ADR-SOURCING-002](#adr-sourcing-002) | SCIM の取り込み元と AD の認証対応を束縛する |

<a id="adr-sourcing-001"></a>

## SCIM の User の削除を論理削除へ統合する

### 背景

外部の IdP の同期は、設定の誤りや誤動作で、大量の User の削除を送ることがある。
完全な削除は、個人識別情報を回復できない形で失う。

### 決定

SCIM の `DELETE /Users/{id}` は即座の完全な削除にせず、プラットフォームのほかの部分と同じ論理削除（`PendingDeletion`、30 日の猶予、その後に匿名化を伴う完全な削除）を行う。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| SCIM の削除を即座の完全な削除にする | 外部の IdP の状態と、すぐにそろう | 誤った同期が、回復できない個人識別情報の喪失を引き起こす | 外部の誤りを、猶予の間に取り戻せない |

### 結果と再検討の条件

SCIM の削除は既存の論理削除の方針に統合され、それを迂回しない。
その代わり、削除した User は猶予の間、内部に残る。SCIM の照会からは消える。
外部の IdP が、猶予のない完全な削除を契約として求めるようになった場合に見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-SOURCING-002 | [SCIM による取り込み](features/scim.md) |

<a id="adr-sourcing-002"></a>

## SCIM の取り込み元と AD の認証対応を束縛する

### 背景

Entra の SCIM によって作成した User と AD のアカウントは、ユーザー名が異なる場合がある。
Entra の sourceAnchor が `mS-DS-ConsistencyGuid` の構成では AD の objectGUID と値が異なる。
同じ User ID とアプリケーションの割り当てを引き続き使用するために、SCIM のライフサイクル管理と AD のパスワード照合を組み合わせる。

### 決定

SCIM の作成元は認証した API トークンの ID で記録する。
管理者が信頼する取り込み元を一つの認証専用 Connector に束縛し、その Connector が sourceAnchor と objectGUID の対応を AD で検証してから認証の対応を保存する。
パスワード確認の配送は既存の暗号化した要求と結果の確定を使う。
解除は SCIM の対応の中の認証用の項目と世代だけを更新する。

### 検討した代替案

| 案 | 利点 | 欠点 | 採否の理由 |
| --- | --- | --- | --- |
| User の名前で SCIM と AD を照合する | 設定が少ない | 名前の衝突によって別人が既存アカウントへサインインできる | 不変 ID と取り込み元の信頼関係を保証できない |
| AD の同期で既存の User とライフサイクルを共有する | 既存の Connector の同期を活用できる | AD と SCIM が同じ User の属性や状態を変更する | 外部の権威が二つになる |
| 認証専用 Connector で照合する | SCIM の User と割り当てを保持して AD で本人確認できる | 管理者による sourceAnchor の設定と関連付けが必要 | 採用する |

Microsoft Entra Connect の [sourceAnchor の設計](https://learn.microsoft.com/en-us/entra/identity/hybrid/connect/plan-connect-design-concepts) では、objectGUID と mS-DS-ConsistencyGuid を選べる。
Okta の [AD インポートの構成](https://help.okta.com/en-us/content/topics/directory/ad-agent-configure-import.htm) は既存ユーザーとの照合規則と委譲認証を備える。
Keycloak の [LDAP フェデレーション](https://www.keycloak.org/docs/latest/server_admin/#_ldap) は LDAP プロバイダーに対応付けたユーザーのパスワードを LDAP で検証する。

### 結果と再検討の条件

対象の SCIM User に作成元の記録がない場合は関連付けを拒否する。
API トークンの更新を取り込み元の識別から独立させる必要が生じた場合は、取り込み元の登録のモデルを見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-SOURCING-032、REQ-SOURCING-034 | [Directory Connector による取り込み](features/directory.md) |
| REQ-SOURCING-033 | [SCIM による取り込み](features/scim.md) |
