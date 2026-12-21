# Directory Connector の実行環境

## 概要

この文書は、閉域の Active Directory と OpenLDAP を読み、Sourcing の [Directory Connector による取り込み](../../sourcing/features/directory.md)の Connector API へ差分を送る実行単位 `idmagic-directory-connector` の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 公開鍵の登録、LDAP の接続と bind、実行の種類の選択、エントリから User と Group の項目への対応付け、バッチの送信と再試行、差分の位置の保存 |
| 行為者 | Connector を配置する運用者、Directory Connector |
| 扱わないもの | 取り込んだ項目の適用と実行の記録は Sourcing の [Directory Connector による取り込み](../../sourcing/features/directory.md)が扱う。入れ子のグループの展開、`posixGroup` の `memberUid`、コンピューターアカウントの読み取り、AD への書き戻し、パスワードの取り込み |

Connector は、AD と同じ閉域に置く単体のバイナリであり、IdMagic へ外向きの HTTPS だけを行う。
状態は、Connector の手元の状態のディレクトリだけに置く。

## モデル

### 設定

Connector は、起動の引数で与えた YAML の設定ファイルと、そこから参照する bind のパスワードのファイルだけを読み、環境変数を読まない。

| 項目 | 内容 | デフォルト値 |
| --- | --- | --- |
| `idmagic.realm_url` | テナントの realm の `https://` の URL。Connector API はこの URL に `/directory-connector/v1` を続けた位置にある | 必須 |
| `idmagic.ca_file` | IdMagic のサーバーの証明書を検証する CA の PEM。省くと OS の信頼する CA を使う | なし |
| `idmagic.proxy_url` | IdMagic への HTTPS を中継する HTTP プロキシの `http://` か `https://` の URL。LDAP への接続には使わない | なし |
| `state_dir` | 秘密鍵、登録の情報、差分の位置を置くディレクトリ | 必須 |
| `ldap.url` | `ldaps://` か `ldap://` の URL | 必須 |
| `ldap.start_tls` | `ldap://` の URL で StartTLS を使うかどうか | `false` |
| `ldap.ca_file` | サーバーの証明書を検証する CA の PEM。省くと OS の信頼する CA を使う | なし |
| `ldap.server_name` | 証明書の検証に使うサーバーの名前。省くと URL のホスト名を使う | なし |
| `ldap.dialect` | `active_directory` か `openldap` | 必須 |
| `ldap.bind_dn` | サービスアカウントの識別名 | 必須 |
| `ldap.bind_password_file` | サービスアカウントのパスワードを置いたファイル。末尾の改行を除いて使う | 必須 |
| `ldap.base_dns` | 検索の起点の識別名の一覧。1 件以上で、どの起点もほかの起点の配下にない | 必須 |
| `ldap.user_filter` | User を選ぶ LDAP のフィルター | 方言のデフォルト値 |
| `ldap.group_filter` | 取り込む Group を選ぶ LDAP のフィルター。省くとグループを読まない | なし |
| `ldap.page_size` | ページングした検索の 1 ページの件数。1 から 1000 | `500` |
| `ldap.attributes` | 正規の属性名から LDAP の属性名への対応のうち、デフォルト値を上書きするもの。`custom:<属性キー>` で単一値のカスタム属性への対応を追加できる | なし |
| `ldap.transforms` | User の標準文字列属性名をキーとする正規表現による置換の設定。属性ごとに `pattern` と `replacement` を指定する | なし |
| `ldap.group_attributes` | Group の `name` の取得元となる LDAP の属性名 | `name: cn` |
| `ldap.group_transforms` | Group の `name` に適用する正規表現による置換の設定 | なし |
| `sync.interval` | 同期を繰り返す間隔 | `5m` |
| `sync.full_interval` | 完全な再同期を行う間隔 | `24h` |
| `sync.authentication_only` | AD の認証専用 Connector として起動する。常駐中の認証要求の取得を行う | `false` |

### 状態のディレクトリ

| ファイル | 内容 |
| --- | --- |
| `connector-key.pem` | Connector の P-256 の秘密鍵。PKCS#8 の PEM |
| `encryption-key.json` | 署名鍵の ID に束縛した別の P-256 の暗号化秘密鍵。再登録で置き換える |
| `enrollment.json` | 登録の応答の Connector の ID、鍵の ID、JWT の `aud` |
| `cursor.json` | 差分の位置 |

### 差分の位置

差分の位置（Sourcing の[用語集](../../sourcing/glossary.md)の SourceCursor）は、最後に完了した実行が読んだ範囲と、次の差分の起点を持つ。

| 項目 | 内容 |
| --- | --- |
| 方言 | 位置を記録したときの `ldap.dialect` |
| 検索の範囲 | 位置を記録したときの `ldap.base_dns`、方言のデフォルト値を補った `ldap.user_filter` と、`ldap.group_filter` |
| サーバー | AD の RootDSE の `dsServiceName`。OpenLDAP では空 |
| uSN | AD の実行を始める前に RootDSE から読んだ `highestCommittedUSN` |
| 変更の起点 | OpenLDAP の実行で検索を始めた時刻の 5 分前 |
| 最後の完全な再同期 | 最後に完了した `full` の実行を始めた時刻 |

### 方言ごとのデフォルト値

| 項目 | `active_directory` | `openldap` |
| --- | --- | --- |
| User のフィルター | `(&(objectCategory=person)(objectClass=user))` | `(objectClass=inetOrgPerson)` |
| 外部の不変 ID | `objectGUID` の 16 バイトを標準の base64（RFC 4648 の 4 節、パディング付き）にした値 | `entryUUID` の文字列 |
| 有効かどうか | `userAccountControl` の `ACCOUNTDISABLE`（`0x2`）が立っていなければ有効 | 常に有効 |
| `preferred_username` | `userPrincipalName` | `uid` |
| `name` | `displayName` | `cn` |
| `given_name` | `givenName` | `givenName` |
| `family_name` | `sn` | `sn` |
| `email` | `mail` | `mail` |
| `employee_number` | `employeeNumber` | `employeeNumber` |
| `department` | `department` | `departmentNumber` |
| `on_premises_immutable_id` | `objectGUID` | なし。`ldap.attributes` でも指定できない |
| Group の外部の不変 ID | User と同じ `objectGUID` の base64 | User と同じ `entryUUID` |
| Group の `name` | `cn` | `cn` |
| Group のメンバー | `member` の DN。1,500 件を超えると `member;range=<始め>-<終わり>` で分けて読む | `member` の DN |

- **判断**：`objectGUID` を base64 にするのは、Entra Connect が `objectGUID` を sourceAnchor にするときと同じ表記にし、Entra の連携で同じ値を使えるようにするためである。
- **判断**：`preferred_username` を `userPrincipalName` にするのは、Entra と同じ名前でサインインし、Entra の定型設定が UPN として読む値をそろえるためである。`sAMAccountName` で取り込む運用者は `ldap.attributes` で上書きする。
- **判断**：`on_premises_immutable_id` は外部の不変 ID と別に写す。`mS-DS-ConsistencyGuid` を sourceAnchor に選んだ AD でも、対応のキーを `objectGUID` に保ち、選択を変えても User を作り直さないためである。Entra Connect は OpenLDAP を同期しないので、`openldap` は写さない。

## 操作

### 運用者による登録

#### REQ-DIRECTORYCONNECTOR-001 登録のコマンドは、手元で作った鍵対の公開鍵だけを送り、秘密鍵を状態のディレクトリだけに置く

- 運用者が登録のコマンドを実行したとき、DirectoryConnector は、登録トークンを標準入力から 1 行読み、新しい P-256 の鍵対を作り、公開鍵の JWK と登録トークンを登録の API へ送る。
- 登録の API が 200 を返したとき、DirectoryConnector は、秘密鍵と登録の応答を状態のディレクトリへ所有者だけが読み書きできる権限で保存し、以前の秘密鍵と登録の情報を置き換える。
- DirectoryConnector は、登録トークンを状態のディレクトリ、ログ、標準出力のどれにも書かない。
- 登録の API が 200 以外を返した場合、DirectoryConnector は、状態のディレクトリを変えず、状態コードとエラーの種類を標準エラーへ出し、0 以外で終了する。
- **判断**：再発行した登録トークンでの登録も新しい鍵対を作る。鍵の更新と失効をサーバー側の再発行（REQ-SOURCING-011）と同じ一つの手順にするためである。

### 同期

#### REQ-DIRECTORYCONNECTOR-002 Connector は、TLS で検証した LDAP の接続だけで bind し、bind のパスワードを外へ出さない

- DirectoryConnector は、`ldaps://` の URL では接続の確立時に、`ldap://` の URL では StartTLS で TLS を確立してから、`ldap.bind_dn` と bind のパスワードで simple bind する。
- `ldap://` の URL で `ldap.start_tls` が `true` でない場合、DirectoryConnector は、起動を拒否し、LDAP へ接続しない。
- サーバーの証明書を構成した CA か OS の信頼する CA で検証できない場合、DirectoryConnector は、bind せずにその回の同期を失敗させ、差分の位置を変えない。
- DirectoryConnector は、bind のパスワードを、ログ、IdMagic への要求、状態のディレクトリのどれにも含めない。
- 設定ファイルに未知のキーがあるか、必須の項目がないか、`idmagic.realm_url` が `https://` でない場合、DirectoryConnector は、起動を拒否し、LDAP にも IdMagic にも接続しない。
- `ldap.base_dns` のある起点が別の起点と同じか、その配下にある場合、DirectoryConnector は、起動を拒否し、LDAP にも IdMagic にも接続しない。
- **判断**：重なる起点を拒否するのは、同じエントリを二度送ると、完全な再同期で送った項目の数と取り込み元の件数が食い違うからである。

#### REQ-DIRECTORYCONNECTOR-003 同期は、差分の位置と完全な再同期の間隔から実行の種類を選ぶ

- 同期の各回を始めたとき、DirectoryConnector は、LDAP を読む前に接続の報告の API を呼ぶ。
- 同期の各回で実行を始めるとき、DirectoryConnector は、次の表で実行の種類と読む User を選ぶ。

| 条件 | 種類 | 読む User |
| --- | --- | --- |
| 位置がない | `full` | 検索の範囲の全件 |
| 位置の方言か検索の範囲が設定と異なる | `full` | 検索の範囲の全件 |
| 位置のカスタム属性の対応が設定と異なる | `full` | 検索の範囲の全件 |
| `active_directory` で、位置のサーバーが接続先の `dsServiceName` と異なる | `full` | 検索の範囲の全件 |
| 最後の完全な再同期から `sync.full_interval` を過ぎた | `full` | 検索の範囲の全件 |
| 上のどれにも当たらない `active_directory` | `incremental` | `uSNChanged` が位置の uSN より大きい User |
| 上のどれにも当たらない `openldap` | `incremental` | `modifyTimestamp` が位置の変更の起点以後の User |

- `active_directory` の実行を始めるとき、DirectoryConnector は、検索の前に RootDSE の `highestCommittedUSN` と `dsServiceName` を読み、次の位置にする。
- `openldap` の実行を始めるとき、DirectoryConnector は、検索を始める時刻の 5 分前を次の位置の変更の起点にする。
- `ldap.group_filter` を設定したとき、DirectoryConnector は、`full` では検索の範囲のグループの全件を、`incremental` では User と同じ uSN か変更の起点より後に変わったグループを読む。
- `incremental` の実行では、DirectoryConnector は、削除の項目を送らない。
- **判断**：削除は `uSNChanged` と `modifyTimestamp` に現れないので、完全な再同期の完了でサーバーが現れなかった User を無効にする（REQ-SOURCING-018）ことで回収する。DirSync は削除を返すが、サービスアカウントに Replicating Directory Changes の権限を求める。
- **判断**：OpenLDAP の起点を 5 分前にするのは、検索の最中の変更と時計のずれを重ねて読むためである。重ねて読んだ項目は、サーバーが `unchanged` として User を書かない（REQ-SOURCING-016）。

#### REQ-DIRECTORYCONNECTOR-004 同期は、検索の範囲のエントリを User の項目へ写し、100 件ずつ送る

- DirectoryConnector は、`ldap.base_dns` の起点を並べた順に、それぞれの配下を `ldap.user_filter` で `ldap.page_size` 件ずつページングして検索し、対応付けに使う属性だけを要求する。
- DirectoryConnector は、各エントリを[方言ごとのデフォルト値](#方言ごとのデフォルト値)と `ldap.attributes` の対応で User の項目へ写し、多値の属性は最初の値を使い、値のない属性を空にする。
- `ldap.attributes` に `custom:<属性キー>` の対応があるとき、DirectoryConnector は、対応する LDAP 属性を読み、`custom_attributes` に属性キーと文字列を入れて送る。値がないか複数あるときは、そのキーの値を空文字列にする。たとえば `custom:on_premises_user_principal_name` を `userPrincipalName` に、`preferred_username` を `sAMAccountName` に対応付けると、AD のサインイン名をユーザー名と別に送れる。
- `active_directory` のエントリを写すとき、DirectoryConnector は、`on_premises_immutable_id` に対応する属性の値のバイト列を標準の base64（RFC 4648 の 4 節、パディング付き）にして写す。
- `active_directory` のエントリを写すとき、DirectoryConnector は、単一の有効な `objectSid` を SID の文字列表現で `ad_object_sid` に写す。
- `objectSid` が欠落または不正な場合、または OpenLDAP のエントリを写すとき、DirectoryConnector は、`ad_object_sid` を省略する。
- `ad_object_sid` の属性対応や変換を指定された場合、DirectoryConnector は、起動を拒否する。
- `openldap` の設定の `ldap.attributes` に `on_premises_immutable_id` がある場合、DirectoryConnector は、起動を拒否し、LDAP にも IdMagic にも接続しない。
- DirectoryConnector は、写した項目を読んだ順に 100 件ずつ、`<実行の ID>-<1 から始まる連番>` のバッチの ID で送り、最後に送った項目の数で実行の完了を報告する。
- 外部の不変 ID か `preferred_username` の属性がないエントリの場合、DirectoryConnector は、そのエントリを送らず、識別名と欠けた属性の名前をログへ出し、残りのエントリの同期を続ける。
- DirectoryConnector は、属性の値をログへ出さない。

#### REQ-DIRECTORYCONNECTOR-010 同期は、属性ごとに設定した正規表現で値を変換する

- `ldap.transforms` のキーに `preferred_username`、`name`、`given_name`、`family_name`、`email`、`employee_number`、`department` 以外の属性名を指定した場合、DirectoryConnector は、起動を拒否し、LDAP にも IdMagic にも接続しない。
- `ldap.group_transforms` のキーに `name` 以外の属性名を指定した場合、DirectoryConnector は、起動を拒否し、LDAP にも IdMagic にも接続しない。
- 各規則の `pattern` が欠落、空文字列または Go の正規表現（RE2）の構文に合わない場合、DirectoryConnector は、起動を拒否し、LDAP にも IdMagic にも接続しない。
- `replacement` が欠落しているか、存在しないキャプチャを参照しているか、`$` の構文が不正な場合、DirectoryConnector は、起動を拒否し、LDAP にも IdMagic にも接続しない。
- 変換を設定した属性に対応する LDAP 属性の値がある場合、DirectoryConnector は、値の中で `pattern` に一致する重ならない箇所をすべて `replacement` で置換する。置換文字列は Go の正規表現の展開構文に従い、`$name` と `${name}` で番号または名前の付いたキャプチャを参照し、`$$` で文字どおりの `$` を表す。
- 置換文字列が空文字列の場合、DirectoryConnector は、一致した箇所を取り除く。一致しなかったキャプチャの参照は空文字列に展開する。
- 設定を省略した場合、または正規表現に一致しない場合、DirectoryConnector は、取得した値をそのまま使う。
- 対応する LDAP 属性の値が欠落か空文字列の場合、DirectoryConnector は、REQ-DIRECTORYCONNECTOR-004 と同じように扱う。変換によって値を補わない。
- DirectoryConnector は、設定の確認（REQ-DIRECTORYCONNECTOR-006）でも同じ変換を適用する。ユーザー名か Group の名前の変換結果が空文字列か空白だけの場合、DirectoryConnector は、エントリの識別名とエラーを報告して確認または同期を中断し、その回の同期の完了を報告せず、差分の位置を変えない。
- 任意属性の変換結果が空文字列の場合、DirectoryConnector は、値のない属性として送る。
- **判断**：変換で空の名前ができたエントリを読み飛ばすと、完全な再同期から欠落した User や Group として無効化または削除され得るので、その回の同期を中断する。
- **判断**：外部の不変 ID と Entra の sourceAnchor の表現を保つ。変換後の属性の妥当性と名前の衝突は Sourcing の [REQ-SOURCING-016](../../sourcing/features/directory.md#connector-による-user-のバッチの送信) と [REQ-SOURCING-030](../../sourcing/features/directory.md#connector-による-group-のバッチの送信) で扱う。

#### REQ-DIRECTORYCONNECTOR-005 同期は、一時的な失敗を同じバッチで送り直し、完了が受理されてから位置を進める

- DirectoryConnector は、Connector API の要求ごとに、新しい `jti` と 2 分後の `exp` を持つ JWT を状態のディレクトリの秘密鍵で署名する。
- 要求が接続の失敗か、408、429、5xx で失敗したとき、DirectoryConnector は、新しい JWT で同じ要求を、1 秒から倍にした間隔で、最初の要求を含めて 5 回まで送る。
- 実行の完了の報告に 200 が返ったとき、DirectoryConnector は、次の位置を状態のディレクトリへ保存する。
- 再試行を使い切るか、408 と 429 以外の 4xx が返った場合、DirectoryConnector は、その回の同期を中断し、位置を変えず、状態コードとエラーの種類をログへ出す。
- 同期を中断した後の次の回では、DirectoryConnector は、保存した位置から新しい実行を始める。
- Connector を常駐させたとき、DirectoryConnector は、前の回が終わってから `sync.interval` を待って次の回を始め、停止の合図を受けたら送信中の要求を待たずに終了する。
- **判断**：IdMagic は位置を持たず（REQ-SOURCING-015）、実行の途中から再開する契約がないので、中断した実行の続きではなく、同じ位置からの新しい実行で回収する。古い実行はサーバー側で `superseded` になる。

#### REQ-DIRECTORYCONNECTOR-009 同期は、User を送り終えてから、選んだグループとその直接のメンバーを Group の項目として送る

- `ldap.group_filter` を設定したとき、DirectoryConnector は、User の項目をすべて送った後、`ldap.base_dns` の起点を並べた順に、それぞれの配下を `ldap.group_filter` でページングして検索し、[方言ごとのデフォルト値](#方言ごとのデフォルト値)と `ldap.group_attributes` の対応で Group の項目へ写す。
- DirectoryConnector は、`ldap.group_attributes.name` に対応する LDAP 属性を名前として読み、`ldap.group_transforms.name` に規則があれば変換する（REQ-DIRECTORYCONNECTOR-010）。
- `ldap.group_attributes` のキーに `name` 以外の属性名を指定するか、対応する LDAP 属性名が空文字列か空白だけの場合、DirectoryConnector は、起動を拒否し、LDAP にも IdMagic にも接続しない。
- `active_directory` のグループの `member` が範囲付きで返ったとき、DirectoryConnector は、`member;range=<次の始め>-*` を、終わりが `*` の範囲が返るまで読み、すべての値をメンバーとする。
- Group のメンバーを写すとき、DirectoryConnector は、検索の範囲の User を外部の不変 ID の属性だけ要求して引いた表で、`member` の DN を User の外部の不変 ID へ写し、表にない DN を送らない。
- DirectoryConnector は、Group の項目を読んだ順に、1 バッチに 100 件以下、メンバーの参照を合わせて 1,000 件以下、本文を 64 KiB 以下にして、User のバッチに続く連番のバッチの ID で送る。
- 1 バッチに収まらないメンバーを持つ Group では、DirectoryConnector は、同じ外部の不変 ID と `name` の項目を、メンバーを分けて続くバッチへ送る。
- 外部の不変 ID か `name` に対応する属性の値がないグループの場合、DirectoryConnector は、そのグループを送らず、識別名と欠けた属性の名前をログへ出し、残りの同期を続ける。
- `ldap.group_filter` を設定しないとき、DirectoryConnector は、グループを読まず、Group の項目を送らない。
- 実行の完了を報告するとき、DirectoryConnector は、User と Group の項目の数の和を送る。
- **判断**：Group を User の後に送るのは、同じ実行で作った User を、Sourcing がメンバーとして解決できるようにするためである。
- **判断**：DN を Connector で外部の不変 ID へ写すのは、DN が名前の変更や移動で変わり、Sourcing が DN を持たないからである。範囲外の DN を送らないのは、Sourcing が取り込んでいない User の所属を扱わないからである。

### 運用者による設定の確認

#### REQ-DIRECTORYCONNECTOR-006 設定の確認は、IdMagic へ送らずに、送るはずの項目の数と送らないエントリを示す

- 運用者が設定の確認のコマンドを実行したとき、DirectoryConnector は、同期と同じ接続、検索、対応付けで検索の範囲の全件を読み、写せた User と Group の項目の数と、送らないエントリの識別名と欠けた属性の名前を標準出力へ出す。
- 運用者が設定の確認のコマンドを実行したとき、DirectoryConnector は、IdMagic へ接続せず、登録を求めず、差分の位置を変えない。
- 設定の確認で LDAP への接続、bind、検索のどれかが失敗した場合、DirectoryConnector は、失敗を標準エラーへ出し、0 以外で終了する。
- **判断**：IdMagic へ送る前に、検索の範囲とフィルターの誤りで多数の User が完全な再同期に現れない事態を、運用者が件数で確かめられるようにする。

### 委譲認証の受信

#### REQ-DIRECTORYCONNECTOR-007 常駐する Connector は同期と独立して暗号化された認証要求を受信する

- 運用者が常駐の `run` を起動したとき、DirectoryConnector は、署名用とは別の P-256 の暗号化鍵を状態のディレクトリへ所有者限定の権限で作成または読み出し、署名 JWT で暗号化能力を登録し、同期と独立して HTTPS の長いポーリングを続ける。
- 署名用の鍵の再登録後に常駐を起動したとき、DirectoryConnector は、その登録に対応する別の暗号化鍵を使い、以前の世代の要求を処理しない。
- 空の応答を受けたとき、DirectoryConnector は、次の取得を要求し、接続が失敗したときは 1 秒待ってから新しい JWT で取得し直す。
- 要求を受け取ったとき、DirectoryConnector は、JWE `ECDH-ES` と `A256GCM` だけで復号し、操作、要求 ID、tenant、Connector、鍵と期限の束縛を検証してから LDAP へ接続する。
- 要求を受け取ったとき、DirectoryConnector は、LDAP の照合と結果の送信を受信から最大 5 秒に制限し、サーバーの発行からの期限も超えて結果を使わせない。
- 未対応の暗号化能力の API を返す旧サーバーへ接続した場合、DirectoryConnector は、委譲の受信だけを停止し、既存の同期を継続する。
- 運用者が `run -once` を実行した場合、DirectoryConnector は、一回の同期だけを行い、認証要求の待機を開始しない。
- 期限に達するか停止の合図を受けたとき、DirectoryConnector は、LDAP の接続と待機をキャンセルし、パスワードをログと状態ファイルへ書かない。

#### REQ-DIRECTORYCONNECTOR-011 認証専用 Connector は AD の sourceAnchor を検証する

- AD の `sync.authentication_only` を有効にして常駐を起動したとき、DirectoryConnector は、暗号化能力の登録と照合要求の取得を行い、User と Group の同期を開始しない。
- 認証専用の設定で `run -once` を指定された場合、DirectoryConnector は、起動を拒否する。
- 操作 `verify_source_anchor` を受けたとき、DirectoryConnector は、設定した検索の範囲で `ldap.attributes.on_premises_immutable_id`（`objectGUID` または `mS-DS-ConsistencyGuid`）の 16 バイトの値を検索し、一件だけ見つかった AD エントリの `objectGUID` を指定値と照合する。
- sourceAnchor の欠落、重複、不一致または objectGUID の不一致がある場合、DirectoryConnector は、照合を拒否する。

### 利用者のパスワードの照合

#### REQ-DIRECTORYCONNECTOR-008 委譲の照合は同期の不変 ID で解決した一件の User とだけ bind する

- 委譲の要求を検証したとき、DirectoryConnector は、設定した検索範囲とフィルターの中で AD の `objectGUID` または OpenLDAP の `entryUUID` から一件のエントリを解決し、検証済み TLS の別の接続でその DN と提示されたパスワードによる simple bind を実行する。
- 操作 `verify_password_for_identifier` の場合、DirectoryConnector は、カスタム属性キーに対応する LDAP 属性もそのエントリから読み、その単一の値と提示された識別子をユーザー名と同じ比較方法で照合する。
- 対応がないか値が欠落、多値、不一致の場合、DirectoryConnector は、利用者の bind を行わず拒否する。
- パスワードが空、検索結果が 0 件または複数件、外部 ID の形式が不正または要求の期限切れの場合、DirectoryConnector は、利用者の bind を行わずに拒否する。
- LDAP がリファーラルを返した場合、DirectoryConnector は、接続先を追ってパスワードを転送せずに拒否する。
- bind が成功したとき、DirectoryConnector は、`accepted` を返し、LDAP の拒否のときは資格情報または AD のアカウントの状態の分類を、接続、TLS とサービスアカウントの失敗では `directory_unavailable` を返す。
- 結果を送信するとき、DirectoryConnector は、新しい署名 JWT を使い、パスワード、DN と LDAP の診断原文を結果へ含めない。
- 結果の送信が通信で失敗した場合、DirectoryConnector は、同じ要求 ID と結果を期限まで再送できるが、LDAP の照合を再実行しない。

## セキュリティ上の考慮

Connector の秘密鍵と bind のパスワードは、Connector の手元のファイルだけにある。
状態のディレクトリとパスワードのファイルは、Connector を動かすアカウントだけが読めるように置く。
Connector はどの待ち受けのポートも開かず、IdMagic と LDAP への外向きの接続だけを行う。

LDAP の接続は、証明書を検証した TLS に限る。
検証を省く設定は持たない。
平文の LDAP で bind すると、閉域の中で bind のパスワードを読まれ、偽のサーバーに渡すおそれがあるためである。

サービスアカウントには、検索の範囲の User と、`ldap.group_filter` を設定するときはグループの読み取り権限だけを与える。
`uSNChanged` と `modifyTimestamp` の差分は、通常の読み取り権限で読める。

## 実現方式

導入、登録、鍵の更新、障害時の運用の手順は [Directory Connector の導入と運用](../../../runbooks/directory-connector.md)が扱う。
