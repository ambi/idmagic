# WAG の発行元の信頼

## 概要

WorkloadIdentity は、テナントが登録した外部の発行元が署名した Workload Authorization Grant（WAG）を検証する。
管理者が信頼登録、公開鍵と発行ポリシーを管理する。
検証済みの主体へのトークンの発行は [OAuth2](../../oauth2/features/workload-authorization-grant.md) が扱う。

## モデル

**WAG 発行元**は、テナント内で発行元と、その発行元から信頼する主体を定義する。
登録は識別子、名前、HTTPS の issuer、検証プロファイル、公開鍵の取得元、受け入れ状態と発行ポリシーを持つ。
公開鍵の取得元は、インラインの JWKS か HTTPS の `jwks_uri` である。
管理者は、OIDC Discovery を使って登録に保存する `jwks_uri` を取得できる。
同じ issuer を複数の発行元が使う場合は、登録ごとに、その発行元を区別する一つの署名済み文字列クレームを指定する。
受け入れ先を指定する `aud_tenant` は発行元とは独立した条件である。

発行ポリシーは、登録の中で一意で作成後に変わらない ID、一つの `resource`、署名済み文字列クレームの完全一致条件、許可スコープとデフォルトスコープを持つ。
ID は、Gateway の操作割当で、ポリシーの条件に一致する外部ワークロードの集合を名指すために使う（[REQ-OAUTH2-115](../../oauth2/features/resource-access.md#req-oauth2-115-外部ワークロードの評価は記録した発行ポリシーへの操作割当で判定する)）。
デフォルトスコープは許可スコープの部分集合である。
`nickname` は表示用であり、発行ポリシーの入力に含めない。

## 操作

### 管理者による登録の管理

#### REQ-WORKLOADIDENTITY-020 WAG の信頼登録は管理者のテナント内でだけ管理できる

- テナント管理者が WAG の受け入れ設定を更新したとき、WorkloadIdentity は、テナントの受け入れ状態を変更する。
- 受け入れ設定のないテナントでは、WorkloadIdentity は、WAG の受け入れを無効として扱う。
- テナント管理者が登録を要求したとき、WorkloadIdentity は、issuer、指定したクレーム、公開 JWKS、発行ポリシーを検証し、要求のテナントに有効な登録を作る。
- テナント管理者が一覧または個別の参照を要求したとき、WorkloadIdentity は、要求のテナントの登録だけを返す。
- テナント管理者が名前、鍵取得元、発行ポリシーまたは登録の有効性を更新したとき、WorkloadIdentity は、指定した項目を一度に確定する。
- 管理者が検証プロファイルを省いて登録するとき、WorkloadIdentity は、`wag` として登録する。
- 管理者が `jwks`、`jwks_uri`、`discover_jwks: true` のうち一つを指定したとき、WorkloadIdentity は、指定した方法で鍵取得元を設定する。
- 管理者が Discovery を指定したとき、WorkloadIdentity は、設定する issuer の OIDC Discovery 文書を取り、文書の `issuer` と設定する issuer との完全一致を確認して `jwks_uri` を保存する。
- 登録時に鍵取得元がないか、登録または更新で複数の取得元を指定したか、Discovery が失敗した場合、WorkloadIdentity は、400 と `invalid_request` を返す。
- 登録が存在しないか別のテナントに属する場合、WorkloadIdentity は、個別の参照または更新を 404 と `wag_provider_not_found` で拒否する。
- インラインの公開鍵を検証するとき、WorkloadIdentity は、鍵 ID が一意な `ES256` 用の P-256 公開鍵、または `PS256`、`RS256` 用の 2,048 ビット以上の RSA 公開鍵を受け入れる。
- 指定した署名用の公開鍵以外の鍵、秘密鍵素材、発行元が重なる登録、または利用できない発行ポリシーを受けた場合、WorkloadIdentity は、設定を保存せず要求を拒否する。
- 登録または更新で発行ポリシーを保存するとき、WorkloadIdentity は、`id` のないポリシーに新しい ID を割り当て、`id` を指定したポリシーには同じ登録の既存の ID を保つ。
- 登録の要求がポリシーの `id` を含むか、更新の要求がその登録にない ID か重複した ID を含む場合、WorkloadIdentity は、400 と `invalid_request` で拒否する。
- 更新で発行ポリシーを除いたとき、WorkloadIdentity は、その ID を以後どの発行ポリシーにも割り当てない。
- **判断**：ID を除いたポリシーへの割当は残るが、ID を再利用しないので、後から作ったポリシーへ古い割当が移らない。

### 管理画面による信頼登録の管理

#### REQ-WORKLOADIDENTITY-024 管理画面は WAG の信頼登録と受け入れ状態を別々に管理する

- テナント管理者が「ワークロード ID 発行元」のタブから WAG の管理を開いたとき、WorkloadIdentity は、管理画面で、Agent への関連付けとは別の一覧と、テナント全体の受け入れ状態を表示する。
- 管理者が発行元を登録または編集するとき、WorkloadIdentity は、管理画面で、専用の画面で発行元と発行ポリシーを一回の保存で送信する。
- 保存が成功したとき、WorkloadIdentity は、管理画面で、参照専用の詳細へ移り、保存した設定を再取得し、成功を一度通知する。
- 保存が拒否されたとき、WorkloadIdentity は、管理画面で、入力を保って編集画面に残り、操作の近くにエラーを表示する。
- 管理者が発行元の有効性またはテナント全体の受け入れ状態を変更するとき、WorkloadIdentity は、管理画面で、対象と影響を示す確認を求め、確認後にだけ変更を送信する。
- 発行元の登録が成功したとき、WorkloadIdentity は、管理画面で、テナント全体の受け入れ状態を変更しない。
- 管理者が既存の発行ポリシーを編集して保存するとき、WorkloadIdentity は、管理画面で、そのポリシーの ID を保って送信する。
- 発行元の有効性の変更を確認させるとき、WorkloadIdentity は、管理画面で、Gateway の評価を通る操作は次の評価から拒否され、トークンを直接検証するサーバーでは発行済みのトークンが期限まで使えることを示す。

### トークン交換のためのアサーションの検証

#### REQ-WORKLOADIDENTITY-021 WAG の検証は入口のテナントに登録された署名鍵とクレームだけを使う

- WAG が提示されたとき、WorkloadIdentity は、入口のテナントで `iss` と設定した区別クレームに完全一致する発行元を一意に選び、登録の公開鍵を `kid` で特定する。
- WAG の `typ` が `oauth-wag+jwt` で、`alg` が指定した鍵の用途と一致し、その鍵で署名を検証できたとき、WorkloadIdentity は、署名されたクレームを検証する。
- 署名の検証を通ったとき、WorkloadIdentity は、署名済み `aud` の唯一の値が認可サーバーの正規 issuer と完全一致し、`sub` と `jti` が空でなく、`iat` から `exp` までが正の長さであることを確かめる。
- `wag` プロファイルで時刻を確認するとき、WorkloadIdentity は、`iat` から `exp` までの長さが最長 300 秒であることを確かめる。
- 時刻を確認するとき、WorkloadIdentity は、秒単位の整数のクレームを使い、現在時刻が `exp` より前で、`iat` が現在時刻より 5 秒を超えて先にないことを確かめる。
- `nbf` が含まれる間、時刻を確認するとき、WorkloadIdentity は、現在時刻が `nbf` 以後であることも確かめる。
- 登録に `aud_tenant` を設定しているとき、WorkloadIdentity は、署名済みの `aud_tenant` とその値の完全一致を確かめる。
- 発行元を一意に特定できないか、登録が無効か、いずれかの検証条件が成立しない場合、WorkloadIdentity は、外部主体を返さず拒否する。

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
ワークロード自体の所有と停止は発行元が担い、IdMagic のテナント管理者は信頼登録とポリシーを管理する。
主体と信頼登録の分担の根拠は [WAG の外部主体を独立した信頼登録で扱う](../decisions.md#adr-workloadidentity-005)に記す。
