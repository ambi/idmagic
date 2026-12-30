# WAG の発行元の信頼とエージェントへの対応付け

## 概要

WorkloadIdentity は、テナントが登録した外部の発行元が署名した Workload Authorization Grant（WAG）を検証し、外部の主体を登録済みの Agent に対応付ける。
管理者は、信頼登録、公開鍵と、Agent への対応付けを管理する。
対応先の Agent のトークンの発行は [OAuth2](../../oauth2/features/workload-authorization-grant.md) が扱う。

## モデル

**WAG 発行元**は、テナント内で発行元と、その発行元から信頼する主体を定義する。
登録は識別子、名前、HTTPS の issuer、検証プロファイル、公開鍵の取得元、識別クレームと受け入れ状態を持つ。

公開鍵の取得元は、インラインの JWKS か HTTPS の `jwks_uri` である。
管理者は、OIDC Discovery を使って登録に保存する `jwks_uri` を取得できる。

同じ issuer を複数の発行元が使う場合は、登録ごとに、その発行元を区別する一つの署名済み文字列クレームを指定する。
受け入れ先を指定する `aud_tenant` は発行元とは独立した条件である。

**識別クレーム**は、外部のエージェントの個体を識別する署名済み文字列クレームの名前である。
**外部主体**は、識別クレームの値である。
OAuth2 は、発行元の ID と外部主体から、トークンに載せる不透明な識別子を導く。

**エージェントへの対応付け**は、発行元の配下で、外部主体を同じテナントの Agent に結び付ける。
対応付けは、安定した ID、対応先の Agent、有効か無効かの状態と、次のどちらか一方の選び方を持つ。

| 選び方 | 対象 | 用途 |
| --- | --- | --- |
| 個別 | 外部主体が、指定した値に完全一致する一つの個体 | 個体ごとに所有者、停止、割り当てを分ける |
| 条件 | 指定した署名済み文字列クレームのすべてに完全一致する個体の集合。条件が空なら、発行元のすべての個体 | 事前に個体を登録せずに、同じ役割の個体をまとめて扱う |

`nickname` は表示用であり、識別クレームと対応付けの条件に使えない。

## 操作

### 管理者による登録の管理

#### REQ-WORKLOADIDENTITY-020 WAG の信頼登録は管理者のテナント内でだけ管理できる

- テナント管理者が WAG の受け入れ設定を更新したとき、WorkloadIdentity は、テナントの受け入れ状態を変更する。
- 受け入れ設定のないテナントでは、WorkloadIdentity は、WAG の受け入れを無効として扱う。
- テナント管理者が登録を要求したとき、WorkloadIdentity は、issuer、指定したクレーム、公開 JWKS を検証し、要求のテナントに有効な登録を作る。
- テナント管理者が一覧または個別の参照を要求したとき、WorkloadIdentity は、要求のテナントの登録だけを返す。
- テナント管理者が名前、鍵取得元または登録の有効性を更新したとき、WorkloadIdentity は、指定した項目を一度に確定する。
- 管理者が検証プロファイルを省いて登録するとき、WorkloadIdentity は、`wag` として登録する。
- 管理者が `wag` の登録で識別クレームを省いたとき、WorkloadIdentity は、`sub` を識別クレームにする。
- `claude_managed_agents` を登録するとき、WorkloadIdentity は、`agent_id` を識別クレームにする。
- `claude_managed_agents` の登録が `agent_id` 以外の識別クレームを指定した場合、WorkloadIdentity は、400 と `invalid_request` で拒否する。
- 識別クレームが `iss`、`aud`、`jti`、`scope`、`aud_tenant`、`nickname` か、発行元を区別するクレームと同じ場合、WorkloadIdentity は、400 と `invalid_request` で拒否する。
- 管理者が `jwks`、`jwks_uri`、`discover_jwks: true` のうち一つを指定したとき、WorkloadIdentity は、指定した方法で鍵取得元を設定する。
- 管理者が Discovery を指定したとき、WorkloadIdentity は、設定する issuer の OIDC Discovery 文書を取り、文書の `issuer` と設定する issuer との完全一致を確認して `jwks_uri` を保存する。
- 登録時に鍵取得元がないか、登録または更新で複数の取得元を指定したか、Discovery が失敗した場合、WorkloadIdentity は、400 と `invalid_request` を返す。
- 登録が存在しないか別のテナントに属する場合、WorkloadIdentity は、個別の参照または更新を 404 と `wag_provider_not_found` で拒否する。
- インラインの公開鍵を検証するとき、WorkloadIdentity は、鍵 ID が一意な `ES256` 用の P-256 公開鍵、または `PS256`、`RS256` 用の 2,048 ビット以上の RSA 公開鍵を受け入れる。
- 指定した署名用の公開鍵以外の鍵、秘密鍵素材、または発行元が重なる登録を受けた場合、WorkloadIdentity は、設定を保存せず要求を拒否する。
- **判断**：issuer、検証プロファイル、発行元を区別するクレーム、識別クレームは更新の対象にしない。個別の対応付けと、トークンの `sub` の意味が、登録した後に変わらないようにするためである。

### 管理者によるエージェントへの対応付けの管理

#### REQ-WORKLOADIDENTITY-028 エージェントへの対応付けは、同じテナントの発行元と Agent の間にだけ作れる

- テナント管理者が、発行元、Agent と、外部主体の値か条件の一方を指定して追加を要求したとき、WorkloadIdentity は、有効な対応付けを作り、`WAGAgentLinkCreated` を発行する。
- テナント管理者が一覧を要求したとき、WorkloadIdentity は、要求のテナントの対応付けを、指定した発行元と Agent で絞って返す。
- テナント管理者が対応先の Agent か有効性を更新したとき、WorkloadIdentity は、指定した項目を一度に確定し、`WAGAgentLinkUpdated` を発行する。
- テナント管理者が対応付けを削除したとき、WorkloadIdentity は、対応付けを取り除き、`WAGAgentLinkDeleted` を発行する。
- 対応付けを追加、更新、削除するとき、WorkloadIdentity は、発行元の設定バージョンを同じトランザクションで進める。
- 外部主体の値と条件の両方を指定したか、どちらも指定しない場合、WorkloadIdentity は、400 と `invalid_request` で拒否する。
- 条件が、空の名前か値、重複した名前、8 個を超えるクレーム、または `nickname`、`iss`、`aud`、`jti`、`scope` を含む場合、WorkloadIdentity は、400 と `invalid_request` で拒否する。
- 外部主体の値が、空か、前後に空白を含むか、1,024 バイトを超える場合、WorkloadIdentity は、400 と `invalid_request` で拒否する。
- 更新が対応先の Agent と有効性のどちらも指定しない場合、WorkloadIdentity は、400 と `invalid_request` で拒否する。
- 同じ発行元に、同じ外部主体の値か、名前と値の組が順序によらず同じ条件の対応付けがすでにある場合、WorkloadIdentity は、409 と `wag_agent_link_conflict` で拒否する。
- 発行元か対応付けが存在しないか別のテナントに属する場合、WorkloadIdentity は、404 と、発行元には `wag_provider_not_found`、対応付けには `wag_agent_link_not_found` で拒否する。
- Agent が存在しないか別のテナントに属する場合、WorkloadIdentity は、422 と `wag_agent_link_agent_not_found` で拒否する。
- 対応先の Agent が削除されたとき、WorkloadIdentity は、対応付けを残し、対応先のないものとして扱う。
- **判断**：対応付けの変更で発行元の設定バージョンを進める。発行の確定と発行済みのトークンの確認が、発行元の変更と同じ一つの比較で対応付けの変更を検出できる。
- **判断**：Agent の削除で個別の対応付けを消さない。消すと、その個体が条件の対応付けへ移り、別の Agent として動けるようになる。

### 管理画面による信頼登録の管理

#### REQ-WORKLOADIDENTITY-024 管理画面は四種類の発行元を一つの一覧と登録にまとめ、WAG の受け入れ状態を分けて管理する

- テナント管理者が「ワークロード ID 発行元」のタブを開いたとき、WorkloadIdentity は、SPIFFE、OIDC、WAG、Claude Managed Agents の発行元を、種類とともに一つの一覧に示し、テナント全体の WAG の受け入れ状態を表示する。
- 管理者が「発行元を追加」を選んだとき、WorkloadIdentity は、一つの登録画面で種類を選ばせ、その種類に要る入力欄だけを表示する。
- 登録した発行元を編集するとき、WorkloadIdentity は、種類を変える入力欄を表示しない。
- 保存が成功したとき、WorkloadIdentity は、管理画面で、参照専用の詳細へ移り、保存した設定を再取得し、成功を一度通知する。
- 保存が拒否されたとき、WorkloadIdentity は、管理画面で、入力を保って編集画面に残り、操作の近くにエラーを表示する。
- 管理者が WAG の発行元の有効性またはテナント全体の受け入れ状態を変更するとき、WorkloadIdentity は、管理画面で、対象と影響を示す確認を求め、確認後にだけ変更を送信する。
- 発行元の登録が成功したとき、WorkloadIdentity は、管理画面で、テナント全体の受け入れ状態を変更しない。
- WAG の発行元の有効性の変更を確認させるとき、WorkloadIdentity は、管理画面で、発行済みのトークンはイントロスペクションで無効になり、トークンを直接検証するサーバーでは期限まで使えることを示す。

#### REQ-WORKLOADIDENTITY-030 管理画面は、WAG の発行元と Agent の詳細から対応付けを管理し、対応先のない外部主体を示す

- 管理者が WAG の発行元の詳細か Agent の資格情報の画面を開いたとき、WorkloadIdentity は、その発行元か Agent の対応付けを、選び方、対象、対応先、状態とともに示し、追加、有効性の変更、削除を行えるようにする。
- 条件を空にして対応付けを追加するとき、WorkloadIdentity は、発行元のすべての個体が対象になることを警告する。
- 個別の対応付けの削除を確認させるとき、WorkloadIdentity は、条件の対応付けに一致する個体は、削除の後にその対応先の Agent として動けることを警告し、個体を止めるには対応付けを無効にすることを示す。
- 管理者が WAG の発行元の詳細を開いたとき、WorkloadIdentity は、直近の交換のうち、対応先がないために拒否した検証済みの外部主体を示し、その値を入力した状態で個別の対応付けを始められるようにする。
- 直近の交換の記録を読めない場合、WorkloadIdentity は、拒否した外部主体を示せないことを表示し、対応付けの操作を使えるままにする。

### トークン交換のためのアサーションの検証

#### REQ-WORKLOADIDENTITY-021 WAG の検証は入口のテナントに登録された署名鍵とクレームだけを使う

- WAG が提示されたとき、WorkloadIdentity は、入口のテナントで `iss` と設定した区別クレームに完全一致する発行元を一意に選び、登録の公開鍵を `kid` で特定する。
- WAG の `typ` が `oauth-wag+jwt` で、`alg` が指定した鍵の用途と一致し、その鍵で署名を検証できたとき、WorkloadIdentity は、署名されたクレームを検証する。
- 署名の検証を通ったとき、WorkloadIdentity は、署名済み `aud` の唯一の値が認可サーバーの正規 issuer と完全一致し、`sub`、`jti` と識別クレームが空でない文字列であり、`iat` から `exp` までが正の長さであることを確かめる。
- `wag` プロファイルで時刻を確認するとき、WorkloadIdentity は、`iat` から `exp` までの長さが最長 300 秒であることを確かめる。
- 時刻を確認するとき、WorkloadIdentity は、秒単位の整数のクレームを使い、現在時刻が `exp` より前で、`iat` が現在時刻より 5 秒を超えて先にないことを確かめる。
- `nbf` が含まれる間、時刻を確認するとき、WorkloadIdentity は、現在時刻が `nbf` 以後であることも確かめる。
- 登録に `aud_tenant` を設定しているとき、WorkloadIdentity は、署名済みの `aud_tenant` とその値の完全一致を確かめる。
- 発行元を一意に特定できないか、登録が無効か、いずれかの検証条件が成立しない場合、WorkloadIdentity は、外部主体を返さず拒否する。

#### REQ-WORKLOADIDENTITY-029 検証済みの外部主体は、個別を条件より優先して一つの対応付けに決まる

- WAG の検証を通ったとき、WorkloadIdentity は、発行元の対応付けから、次の表に従って一つを選ぶ。

| 外部主体に一致する個別の対応付け | 一致する有効な条件の対応付け | 結果 |
| --- | --- | --- |
| 有効 | 問わない | 個別の対応付けを選ぶ |
| 無効 | 問わない | 拒否する |
| なし | 一つ | 条件の対応付けを選ぶ |
| なし | 二つ以上 | 拒否する |
| なし | なし | 拒否する |

- 対応付けを読めない場合、WorkloadIdentity は、拒否する。
- 対応付けを選べずに拒否するとき、WorkloadIdentity は、検証済みの発行元と外部主体を、監査のために OAuth2 へ返す。
- **判断**：個別の対応付けを使えないときに条件の対応付けへ移らない。止めた個体が、まとめた側の Agent として動き続けるためである。
- **判断**：条件どうしは具体性で順位を付けない。対応付けを一つ足しただけで既存の個体の対応先が変わることを防ぐ（[ADR-WORKLOADIDENTITY-002](../decisions.md#adr-workloadidentity-002)）。

#### REQ-WORKLOADIDENTITY-022 外部 JWKS の検証鍵は有効な登録の接続先から取得する

- 管理者が Discovery を要求したか、交換の検証で登録済みの `jwks_uri` から鍵を取るとき、WorkloadIdentity は、公開 IP に到達する HTTPS の接続を使い、リダイレクトを拒否する。
- 外部 JWKS を使う登録を一意に選んだとき、WorkloadIdentity は、その登録に保存された `jwks_uri` の鍵を取得し、最長 5 分再利用する。
- 有効期間内の鍵集合に `kid` がないとき、WorkloadIdentity は、同じ URI を再取得して鍵を探す。
- 同じ URI に取得が重なったとき、WorkloadIdentity は、その取得を一つにまとめる。
- 未知の鍵による再取得または取得失敗から 10 秒が経過していない場合、WorkloadIdentity は、同じ URI への再取得を抑止する。
- 鍵の取得に失敗し、有効期間内の鍵集合にも対象の鍵がない場合、WorkloadIdentity は、外部主体を返さず交換を拒否する。

#### REQ-WORKLOADIDENTITY-023 Claude Managed Agents のプロファイルは発行元の顧客と署名済みの時刻を確認する

- `claude_managed_agents` プロファイルの WAG を検証するとき、WorkloadIdentity は、署名方式が `ES256` で、`nbf` があり、`iat` から `exp` までが最長 45 秒であることを確かめる。
- `claude_managed_agents` の署名を検証したとき、WorkloadIdentity は、署名済みの `tenant` が登録した発行元 URL の最後のパス要素に一致し、`platform` が `managed_agents` であることを確かめる。
- `claude_managed_agents` の検証条件を満たさない場合、WorkloadIdentity は、外部主体を返さず交換を拒否する。
- **判断**：ヘッダーとクレームの形は、2026-12-13 に確認した [Claude Managed Agents の公開手順](https://platform.claude.com/docs/en/managed-agents/accept-workload-authorization-grants)を参照する。

## セキュリティ上の考慮

署名の検証前に読み込んだ値は、同じテナントの登録と検証鍵を選ぶためにだけ使う。
JWT に含まれる URL や公開鍵は、発行元の信頼を設定する入力として扱わない。
外部の鍵の取得先は管理操作の Discovery または指定で確定し、交換の検証では保存済みの `jwks_uri` にだけ接続する。
交換のたびに Discovery を行わないため、接続先を変えられるのは管理者の操作だけである。

署名を検証できた発行元の主体でも、対応先の Agent がなければ拒否する。
条件の対応付けは、発行元が後から作る個体も対象にする。個体ごとに所有者と停止を分ける必要があれば、個別の対応付けを使う。
外部主体を Agent に対応付ける根拠は [WAG の外部主体を、登録済みの Agent に対応付ける](../decisions.md#adr-workloadidentity-005)に記す。
