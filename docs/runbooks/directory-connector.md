# Directory Connector の導入と運用

## 概要

この手順書は、利用者の閉域に `idmagic-directory-connector` を配置し、IdMagic に登録して、AD または OpenLDAP の User を取り込み続けるための運用作業を扱う。
Connector の振る舞いは [Directory Connector の実行環境](../modules/directory-connector/features/runtime.md)が、IdMagic 側の取り込みは [Directory Connector による取り込み](../modules/sourcing/features/directory.md)が定める。

## 配置

| 項目 | 要件 |
| --- | --- |
| ホスト | AD の DC または OpenLDAP のサーバーへ到達できる、閉域の Linux か Windows のホスト。DC そのものに置かない |
| 外向きの通信 | IdMagic の realm の URL への HTTPS（443）と、LDAP のサーバーへの LDAPS（636）か StartTLS の LDAP（389） |
| 内向きの通信 | なし。Connector は待ち受けのポートを開かない |
| 実行のアカウント | Connector だけに使う OS のアカウント。状態のディレクトリとパスワードのファイルを、このアカウントだけが読めるようにする |
| 配置の数 | 一つの Connector の登録につき一つ。同じ登録を二台で同時に動かさない。新しい実行が他方の実行を打ち切り合うためである |

## 最小権限のサービスアカウント

| ディレクトリ | 与える権限 |
| --- | --- |
| Active Directory | 通常のドメインユーザー。検索の範囲の OU に対するデフォルトの読み取り権限で足り、グループの `objectGUID`、`cn`、`member` もデフォルトで読める。Replicating Directory Changes などの追加の権限は与えない |
| OpenLDAP | `ldap.base_dns` の配下の User の、対応付けに使う属性、`entryUUID`、`modifyTimestamp` の読み取り（`read`）だけを許す ACL。`ldap.group_filter` を設定する場合は、配下のグループの `entryUUID`、`cn`、`member`、`modifyTimestamp` の読み取りも許す |

サービスアカウントのパスワードは、パスワードのファイルに 1 行で置く。

## 導入

1. バイナリを `/opt/idmagic-directory-connector/`（Windows では `C:\Program Files\IdMagic\DirectoryConnector\`）へ置く。
2. 状態のディレクトリ（例 `/var/lib/idmagic-directory-connector`）を作り、実行のアカウントだけが読み書きできる権限（`0700`）にする。
3. パスワードのファイルを作り、実行のアカウントだけが読める権限（`0600`）にする。
4. 設定ファイルを作る。

```yaml
idmagic:
  realm_url: https://idp.example.com/realms/acme
state_dir: /var/lib/idmagic-directory-connector
ldap:
  url: ldaps://dc1.corp.example.com:636
  dialect: active_directory
  ca_file: /etc/idmagic-directory-connector/corp-ca.pem
  bind_dn: CN=svc-idmagic,OU=Service Accounts,DC=corp,DC=example,DC=com
  bind_password_file: /etc/idmagic-directory-connector/bind-password
  base_dns:
    - OU=Staff,DC=corp,DC=example,DC=com
    - OU=Contractors,DC=corp,DC=example,DC=com
  group_filter: (&(objectClass=group)(cn=idmagic-*))
sync:
  interval: 5m
  full_interval: 24h
```

StartTLS を使う場合は、`url` を `ldap://dc1.corp.example.com:389` にし、`start_tls: true` を足す。
平文の LDAP で bind する設定は起動時に拒否される。

`base_dns` には同期する OU を並べる。互いに含み合う OU は拒否されるので、親の OU だけを書く。

`group_filter` は、取り込むグループを選ぶ LDAP フィルターである。省くとグループを読まない。
グループは `base_dns` の配下から探すので、グループの OU も `base_dns` に含める。
OpenLDAP では `(objectClass=groupOfNames)` のように書く。

IdMagic の Group の名前は `cn` になり、直接のメンバーのうち取り込んだ User だけが所属になる。
入れ子のグループのメンバー、取り込んでいない User、コンピューターは所属にならない。

取り込んだ Group は上流の管理になり、同期のたびに、この Connector の User の所属をディレクトリに合わせる。
管理画面で足した、この Connector の User の所属は、次にそのグループが同期に現れたときに外れる。

IdMagic へ HTTP プロキシを通して出る場合は、`idmagic:` の下に `proxy_url: http://proxy.corp.example.com:8080` を足す。LDAP への接続はプロキシを通らない。

5. IdMagic に送る前に、設定の確認のコマンドで LDAP の読み取りを確かめる。IdMagic へは何も送らず、登録も要らない。

```sh
idmagic-directory-connector check -config /etc/idmagic-directory-connector/config.yaml
```

出力の送るはずの User と Group の数が AD 上の対象の数と大きく違う場合は、`base_dns`、`user_filter`、`group_filter` を直してから登録へ進む。
完全な再同期は、現れなかった User を IdMagic で無効にし、現れなかった Group を削除するためである。

## 登録

1. テナントの管理者が、管理 API の `POST /api/admin/v1/directory-connectors` で Connector を作り、応答の登録トークンを受け取る。トークンは 1 時間で期限が切れる。
2. Connector のホストで、実行のアカウントとして登録のコマンドを実行し、標準入力へ登録トークンを渡す。

```sh
idmagic-directory-connector enroll -config /etc/idmagic-directory-connector/config.yaml
```

3. 成功すると、状態のディレクトリに `connector-key.pem` と `enrollment.json` ができる。登録トークンはどこにも保存されない。

## 起動

常駐させるときは `run` を、一回だけ同期するときは `run -once` を使う。

```sh
idmagic-directory-connector run -config /etc/idmagic-directory-connector/config.yaml
```

Linux では systemd のユニットとして、Windows ではタスク スケジューラの「起動時」のタスクとして、実行のアカウントで動かす。
ログは JSON Lines で標準エラーへ出るので、サービスマネージャーのログへ集める。

## パスワードの照合を委譲する

1. `run -once` で同期を完了し、取り込んだ User の ID を確認する。
2. 常駐の `run` を起動する。暗号化用公開鍵の登録と認証要求の取得は同期と独立して動く。
3. 管理画面の Connector の詳細から「委譲認証」へ進み、暗号化能力が登録済みであることを確かめる。
4. 取り込んだ User の ID と AD のパスワードで接続の試験を行う。試験はセッションを発行せず、入力したパスワードは送信後に消える。
5. 委譲認証を有効にする。ローカルパスワードが残る User がいる場合は有効化が拒否されるため、既存の認証方式と移行方針を確認してから解消する。

Connector または DC が使えない間は、対象の User のパスワード認証が失敗する。
ローカルパスワードへの自動的な切り替えは行わず、AD でのパスワード変更は AD 側で行う。
鍵の再登録後は常駐を再起動し、新しい能力を登録する。
委譲を有効にしたまま、委譲を解釈できない旧サーバーへ戻さない。

## Entra の SCIM 同期と AD の委譲認証を併用する

Entra を User のライフサイクルの取り込み元にし、閉域の AD へパスワードの照合を委譲する構成に使う。

1. IdMagic の管理画面で Entra 専用の SCIM API トークンを発行し、トークンの ID を控える。元の AD UPN を保存する場合は、文字列型の単一値のカスタム属性を登録する。
2. Connector の登録画面で信頼する SCIM API トークンの ID と、任意の AD UPN の保存先の属性キーを入力する。登録トークンから Connector を登録する。
3. Connector の設定ファイルに `sync.authentication_only: true` を設定する。`ldap.attributes.on_premises_immutable_id` は Entra Connect が使用する sourceAnchor の AD 属性に合わせる。

   ```yaml
   ldap:
     attributes:
       on_premises_immutable_id: mS-DS-ConsistencyGuid
   sync:
     authentication_only: true
   ```

4. 常駐プロセスを起動して暗号化能力を登録し、委譲認証を有効にする。
5. Entra の SCIM プロビジョニングの対象属性に、次の単一値の文字列属性を追加して対応付ける。設定した取り込み元の SCIM Discovery でも拡張を確認できる。

   | Entra の値 | SCIM の対象属性 |
   | --- | --- |
   | AD の sourceAnchor の base64 表記（Entra の `onPremisesImmutableId` に対応する値） | `urn:ietf:params:scim:schemas:extension:idmagic:2.0:User:onPremisesImmutableId` |
   | 元の AD UPN（設定したソース属性または同期したディレクトリ拡張の値） | `urn:ietf:params:scim:schemas:extension:idmagic:2.0:User:onPremisesUserPrincipalName` |

   Entra の属性マッピングで実際に選択できる属性と送信値を確認する。
   手順は [Microsoft の SCIM 拡張属性の設定](https://learn.microsoft.com/en-us/entra/identity/app-provisioning/customize-application-attributes#provisioning-a-custom-extension-attribute-to-a-scim-compliant-application) を参照する。
   sourceAnchor は [Entra Connect の構成](https://learn.microsoft.com/en-us/entra/identity/hybrid/connect/plan-connect-design-concepts#sourceanchor) に従って確定する。
6. 検証用の AD と Entra の UPN が異なる User を同期し、IdMagic で対応する User ID とカスタム属性の値を確認する。
7. AD 管理者に対象の `objectGUID` を確認してもらう。PowerShell で `([Convert]::ToBase64String((Get-ADUser -Identity yamada).ObjectGUID.ToByteArray()))` を実行すると、Connector が使う表記を取得できる。
8. Connector の委譲認証画面で User ID と `objectGUID` の base64 表記を入力し、「検証して関連付ける」を実行する。
9. IdMagic のユーザー名と AD のパスワードでログインし、対応する User ID であることを確認する。解除後は同じパスワードによるログインが拒否され、SCIM の User と割り当てが残ることを確認する。

関連付けの解除は同じ画面で User ID を指定して実行する。
既存の SCIM User に作成元の記録がない場合、IdMagic は関連付けを拒否する。
本機能の取り込み元は API トークンの ID で識別するため、別のトークンを発行しても同じ取り込み元として扱われない。

## Entra のドメインフェデレーションと併用する

Entra Connect が同じ AD を Entra へ同期し、IdMagic が Entra のドメインフェデレーションのサインインを担う構成では、取り込んだ User の UPN と sourceAnchor を Entra の利用者に合わせる。
Entra Connect の実際の選択を[確認してから](entra-domain-federation.md#immutableid-を同期側と合わせる)、Connector の対応付けを合わせる。
Entra Connect の sourceAnchor が `objectGUID` なら設定を足す必要はない。

| Entra の値 | IdMagic の User | AD の方言のデフォルト |
| --- | --- | --- |
| UPN | ユーザー名（`preferred_username`） | `userPrincipalName` |
| `onPremisesImmutableId` | 組み込みの属性 `on_premises_immutable_id` | `objectGUID` のバイト列の base64 |

Entra Connect の sourceAnchor が `mS-DS-ConsistencyGuid` の場合は、設定ファイルで上書きする。
上書きしても、IdMagic が AD の User を見分けるキーは `objectGUID` のままなので、User は作り直されない。

```yaml
ldap:
  attributes:
    on_premises_immutable_id: mS-DS-ConsistencyGuid
```

`objectGUID` の構成も明示する場合は、同じキーの値を `objectGUID` にする。
どちらも AD の生バイトを Connector が Base64 にするので、表示用の GUID 文字列や Base64 済みの文字列を AD に代入しない。

対応付けの変更後は `check` で対象人数を確認し、Connector を再起動して、次の完全な再同期（`sync.full_interval`）の完了を待つ。

急ぐ場合は Connector を止め、`state_dir` 内の `cursor.json` だけを削除して起動する。
`enrollment.json` と `connector-key.pem` は残す。

完全な再同期は検索範囲に現れないユーザーを無効にするので、先に範囲を確認する。
その後、[Graph の実値との比較](entra-domain-federation.md#immutableid-を同期側と合わせる)まで行う。

`userPrincipalName` のない AD のアカウントは取り込まれず、`check` の出力に送らないエントリとして現れる。
Entra を使わず `sAMAccountName` で取り込む場合は、`attributes:` に `preferred_username: sAMAccountName` を足す。

取り込んだ後、管理画面の Entra ドメインフェデレーションの追加で、通常の保存先 `on_premises_immutable_id` を使って保存する。
内部の属性名を入力する必要はない。
保存の結果に、UPN がフェデレーションしたドメインに属さない取り込んだユーザーの数が出た場合は、AD の UPN サフィックスか `attributes:` の上書きを確かめる。
そのユーザーは Entra にサインインできない。

## 同期する属性を正規表現で変換する

たとえば AD の UPN が `yamada@corp.local` で、IdMagic では `yamada@example.com` を使う場合、設定ファイルに次の項目を追加する。

```yaml
ldap:
  transforms:
    preferred_username:
      pattern: '([^@]+)@corp\.local$'
      replacement: '${1}@example.com'
    email:
      pattern: '@corp\.local$'
      replacement: '@example.com'
  group_attributes:
    name: cn
  group_transforms:
    name:
      pattern: '^'
      replacement: 'AD-'
```

`ldap.transforms` には `preferred_username`、`name`、`given_name`、`family_name`、`email`、`employee_number`、`department` の規則を指定できる。
それぞれ `ldap.attributes` で上書きした LDAP 属性か、方言のデフォルトの属性から取得した値に置換を適用する。

Group の名前にも同じ形式で `ldap.group_transforms.name` を指定できる。
Group の名前の取得元は `ldap.group_attributes.name` で指定し、省略時は `cn` を使う。

`pattern` は [Go の正規表現の構文](https://pkg.go.dev/regexp/syntax)で指定する。
値の中で一致する箇所をすべて置換し、一致しない値はそのまま使う。
`replacement` にはキャプチャの参照（`${1}`、`${name}`）や空文字列を指定できる。

| 目的 | `pattern` | `replacement` | 入力と出力 |
| --- | --- | --- | --- |
| サフィックスの除去 | `@corp\.local$` | `''` | `yamada@corp.local` → `yamada` |
| プレフィックスの追加 | `^` | `staff-` | `yamada` → `staff-yamada` |
| 大文字小文字を区別しないサフィックスの置換 | `(?i)@corp\.local$` | `@example.com` | `yamada@CORP.LOCAL` → `yamada@example.com` |

不正な正規表現や存在しないキャプチャを参照する規則は起動時に拒否される。
変換後のユーザー名または Group の名前が空文字列か空白だけの場合、確認や同期はエラーで中断する。
任意属性を空文字列に変換した場合は IdMagic 上の値を消す。
LDAP 属性の値が欠落していれば、変換によって値を補うことはない。

1. Connector を止め、設定ファイルを編集する。
2. `check` で設定と検索範囲の件数を確認する。
3. `state_dir` 内の `cursor.json` だけを削除して Connector を起動し、完全な再同期を実行する。
4. 管理画面でユーザー名と同期の失敗を確認する。名前が既存の User と衝突した項目は `username_conflict` になる。

設定の変更や取り消しにも同じ手順を使う。
取り消すときは `ldap.transforms` または `ldap.group_transforms` 内の対応する属性の項目を削除する。
完全な再同期では Connector と外部の不変 ID で対応する User の名前を更新するため、User ID とアプリケーションの割り当てを保つ。

## 鍵の更新と失効

1. 管理者が管理 API の `POST /api/admin/v1/directory-connectors/{connector_id}/enrollment-tokens` で登録トークンを再発行する。この時点で以前の鍵は使えなくなる。
2. Connector を止め、新しい登録トークンで登録のコマンドを実行する。新しい鍵対が作られ、以前の鍵を置き換える。
3. Connector を起動する。差分の位置は残るので、次の同期は前回の続きから始まる。

ホストを失った、または鍵の漏えいが疑われるときも同じ手順で失効させる。
Connector を廃止するときは、管理 API で Connector を無効化し、状態のディレクトリを消す。

## 障害時の対応

| 症状 | 原因の候補 | 対応 |
| --- | --- | --- |
| ログに TLS の検証の失敗が出る | `ca_file` が DC の証明書の発行者と合わない、`server_name` が証明書の名前と合わない | 正しい CA を置くか `server_name` を直す。検証を省く設定はない |
| ログに `invalid_token` の 401 が出る | 再発行で鍵が失効した、Connector が無効化された、ホストの時計が 60 秒より大きくずれている | 時計を合わせる。直らなければ鍵の更新の手順で登録し直す |
| ログに bind の失敗が出る | サービスアカウントのパスワードの期限切れ、ロック | AD 側で直し、パスワードのファイルを更新する。Connector の再起動は要らない |
| 同期が中断を繰り返す | IdMagic への到達の失敗、IdMagic の 5xx | 再試行は自動で行う。中断しても差分の位置は進まないので、復旧後の次の同期で回収される |
| 多数の User が無効になった | `base_dns` か `user_filter` の誤りで、完全な再同期に User が現れなかった | `check` で件数を確かめて設定を直す。次の完全な再同期で現れた User は再び有効になる。検索の範囲を変えると次の同期は自動で完全な再同期になる |
| AD で削除した User が IdMagic に残る | 差分は削除を読まない | 次の完全な再同期で無効になる。急ぐ場合は Connector を止め、状態のディレクトリの `cursor.json` を消して起動し、完全な再同期を行わせる |
| DC を入れ替えた | uSN は DC ごとの値である | 対応は要らない。接続先の DC が変わると、次の同期は自動で完全な再同期になる |
| 多数の Group が削除の候補になり、実行が承認待ちになった | `group_filter` か `base_dns` の誤りで、完全な再同期にグループが現れなかった | 承認せずに破棄し、`check` で件数を確かめて設定を直す。誤りでなければ管理 API で承認する |
| 取り込みの失敗に `group_name_conflict` が出る | 取り込むグループの `cn` と同じ名前の Group が IdMagic にすでにある | どちらかの名前を変える。IdMagic は名前の一致で既存の Group を引き取らない。AD のグループが変わらなければ差分に現れないので、次の完全な再同期で取り込まれる |
| グループの所属が IdMagic に現れない | メンバーが取り込みの範囲の外にいる、入れ子のグループを通したメンバーである | メンバーの User を `base_dns` と `user_filter` の範囲に入れる。入れ子のグループは展開しない |
| 取り込みの失敗に `attribute_conflict` が出る | 取り込んだ User の `on_premises_immutable_id` を、手で作った User などがすでに持っている | 重なる User の値を管理画面か CSV で直す。AD のエントリが変わらなければ差分に現れないので、次の完全な再同期で取り込まれる |

取り込みの結果は、管理 API の取り込みの実行の一覧と詳細（REQ-SOURCING-019）で、件数と失敗した項目を確かめる。
