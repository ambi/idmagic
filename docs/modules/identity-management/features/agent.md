# エージェント

## 概要

この文書は、非人間のプリンシパル `Agent` を、管理者が登録し、資格情報を束縛し、停止し、削除する機能の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | `Agent` の登録、所有者、`OAuth2Client` への資格情報の束縛、更新、無効化と再有効化、停止（キル）、削除 |
| 行為者 | 管理者 |
| コードの機能スライス | `idmagic/idmanagement/agent` |
| 扱わないもの | Agent がトークン交換の actor として振る舞う委譲と、Agent のトークンの発行の可否は `OAuth2` が扱う。資格情報そのもの（クライアントの秘密情報と鍵）は `OAuth2Client` が持つ |

## モデル

`Agent` は、テナントに属する Aggregate root である。
自身の資格情報を持たず、`AgentCredentialBinding` で既存の `OAuth2Client` に束縛してトークンを得る。

| 項目 | 内容 |
| --- | --- |
| `id` | URL セーフなスラッグ |
| `name`、`description` | 名前と説明。名前の正規化、比較、一意性は[名前](../data.md#値オブジェクト)の定義に従う |
| `kind` | `autonomous`（人の都度の承認なしに動く）または `supervised`（人の監督の下で動く） |
| 所有者 | 同じテナントの User（`owner_user_id`）か人の Group（`owner_group_id`）のどちらか一つ |
| `status` | `Active`、`Disabled`、`Killed` |
| 束縛 | 束縛した `OAuth2Client` の `client_id` の集合。一つの `OAuth2Client` は一つの Agent にだけ束縛できる |

- **判断**：`Agent` を `User` と `OAuth2Client` に並ぶ第 3 のプリンシパルにする理由は、[Agent を OAuth2Client に束縛する第 3 のプリンシパルとする](../decisions.md#agent-を-oauth2client-に束縛する第-3-のプリンシパルとする)。
- **判断**：すべての Agent に所有者を求める。誰も責任を持たない非人間のアイデンティティを残さないためである。
- **判断**：チームで運用する Agent を一人の離任で止めないように、Group も所有者に選べるようにする。所有者を一つに限るのは、責任者を一意に答えられるようにするためである。

## 状態遷移

### AgentLifecycle

`Active` は通常の稼働、`Disabled` は元に戻せる運用停止、`Killed` は一方向の緊急停止である。
`Active` 以外の Agent には、新しいトークンを発行しない。
`Deleted` は記録を消した後の状態であり、以後の操作は存在しない Agent と同じに扱う。

<!-- spec:state-machine idmagic/idmanagement/testdata/AgentLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| Active | initial | 通常稼働。新しいトークンを発行できる唯一の状態である |
| Disabled | — | 復元可能な運用停止 |
| Killed | terminal | 一方向の緊急停止。復元できない |
| Deleted | terminal | 記録と束縛を消した |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| Active | AgentUpdated | — | Active |  |
| Disabled | AgentUpdated | — | Disabled |  |
| Active | AgentDisabled | — | Disabled |  |
| Disabled | AgentEnabled | owner.active | Active |  |
| Active | AgentKilled | — | Killed |  |
| Disabled | AgentKilled | — | Killed |  |
| Active | AgentDeleted | — | Deleted |  |
| Disabled | AgentDeleted | — | Deleted |  |
| Active | AgentCredentialBound | — | Active |  |
| Disabled | AgentCredentialBound | — | Disabled |  |
| Active | AgentCredentialUnbound | — | Active |  |
| Disabled | AgentCredentialUnbound | — | Disabled |  |
| Killed | AgentCredentialUnbound | — | Killed |  |

| State | 更新 | 無効化 | 再有効化 | 停止 | 削除 | 資格情報の束縛 | 束縛の解除 | 所有者の停止に伴う無効化 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Active | → Active（値が変わる）<br>何もしない（値が変わらない） | → Disabled | 何もしない（所有者が Active）<br>拒否：409 agent_owner_inactive（所有者が Active でない） | → Killed | → Deleted | → Active（束縛していない）<br>何もしない（同じ Agent に束縛済み） | → Active（束縛している）<br>何もしない（束縛していない） | → Disabled |
| Disabled | → Disabled（値が変わる）<br>何もしない（値が変わらない） | 何もしない | → Active（所有者が Active）<br>拒否：409 agent_owner_inactive（所有者が Active でない） | → Killed | → Deleted | → Disabled（束縛していない）<br>何もしない（同じ Agent に束縛済み） | → Disabled（束縛している）<br>何もしない（束縛していない） | 何もしない |
| Killed | 拒否：409 agent_killed | 拒否：409 agent_killed | 拒否：409 agent_killed | 拒否：409 agent_killed | 拒否：409 agent_killed | 拒否：409 agent_killed | → Killed（束縛している）<br>何もしない（束縛していない） | 何もしない |
| Deleted | 拒否：404 agent_not_found | 拒否：404 agent_not_found | 拒否：404 agent_not_found | 拒否：404 agent_not_found | 拒否：404 agent_not_found | 拒否：404 agent_not_found | 拒否：404 agent_not_found | 何もしない |

<!-- /spec:state-machine -->

## 操作

### 権限の材料の一覧

#### REQ-IDMANAGEMENT-106 管理者は Agent の権限の材料を評価結果と区別して一覧する

- 管理者が Agent の権限の材料を要求したとき、IdManagement は、対象 Agent の束縛先のクライアントの識別子、名前、スコープ、クライアントごとの最終のトークン発行時刻、代行を付与した利用者の識別子、スコープ、状態、期限と、最終のトークン発行時刻を返す。
- 代行の付与を返すとき、IdManagement は、応答の `as_of` において `Granted` で期限より前の付与だけを有効と表示し、期限と同じ時刻の付与と撤回した付与を無効と表示する。
- 束縛先のクライアントが存在しない場合、IdManagement は、その識別子を欠落として返し、スコープを推測しない。
- 最終のトークン発行を返すとき、IdManagement は、REQ-IDMANAGEMENT-094 と同じ監査の種別から対象 Agent の最新の時刻を返す。
- クライアントごとの最終のトークン発行を返すとき、IdManagement は、同じ監査の種別のうち `clientId` がそのクライアントである記録の最新の時刻を返す。
- 発行記録がない場合、IdManagement は、最終発行の時刻を省く。
- 管理者が一覧を再取得したとき、IdManagement は、付与と束縛先の現在の保存値を読み直す。
- 管理者が別テナントか存在しない Agent を要求した場合、IdManagement は、404 と `agent_not_found` で拒否する。
- 材料の読み取りに失敗した場合、IdManagement は、不完全な材料を成功の応答として返さない。
- 管理者が Agent の詳細を開いたとき、IdManagement は、「アクセス」の節に、代行付与、束縛先のスコープ、最終発行、Agent が割当を持つ MCP サーバーと使えるスコープ、設定のある層のガードレールを読み取り専用で示す。
- 管理画面が材料の一部を読み取れなかった場合、IdManagement は、「アクセス」の節に失敗と再試行を示し、読めた材料だけを示さず、詳細のほかの操作を使えるままにする。
- 管理画面が一覧を表示するとき、IdManagement は、条件式と関係を評価しておらず現在の許可を保証しないことを明示する。
- 関係一覧が取得上限に達した場合、IdManagement は、不完全な一覧であることを管理画面で明示する。
- **判断**：この一覧は登録した権限の材料を確認するためのものである。個々の利用者、対象、要求時刻における実行の可否は既存の評価が決める。

### MCP サーバーの割当

#### REQ-IDMANAGEMENT-120 管理者は Agent の画面で、その Agent への MCP サーバーの割当を追加、変更、取り消しする

- 管理者が Agent の「MCP サーバー」の画面を開いたとき、IdManagement は、その Agent に直接付けた割当を、MCP サーバーの名前と許すスコープとともに示す。
- 管理者が追加するとき、IdManagement は、`active` の MCP サーバーのうち、その Agent にまだ割り当てていないものだけを候補に示す。
- 管理者が追加、範囲の変更、取り消しを確定したとき、IdManagement は、[REQ-OAUTH2-119](../../oauth2/features/admin-access.md) と同じ規則で、一つの差分として書く。
- IdManagement は、その画面に、ユーザーの代理で使うには、使うユーザーにも同じ MCP サーバーの割当が要ることと、エージェントの Group を通した割当は MCP サーバーの画面で確かめることを示す。
- 管理者が割当を持つ MCP サーバーを表示したとき、IdManagement は、Claude Code か Codex のメタデータ文書の URL を `client_id` に持つ Agent では、その製品の接続の手順（[REQ-OAUTH2-119](../../oauth2/features/admin-access.md)）を示す。
- 割当の一覧が取得上限に達した場合、IdManagement は、ほかの割当が存在し得ることを示し、取り消しと範囲の変更を確定させない。
- 操作が失敗した場合、IdManagement は、失敗を表示し、選択を保持する。

### サインインポリシーの上書き

#### REQ-IDMANAGEMENT-121 管理者は Agent の画面で、その Agent を使うユーザーのサインインポリシーを上書きする

- 管理者が Agent の詳細を開いたとき、IdManagement は、実効のサインインポリシーと、それがテナントのデフォルトか、Agent の上書きかを示す。
- 管理者が上書きを保存したとき、IdManagement は、[REQ-OAUTH2-142](../../oauth2/features/authorization.md) の規則としてその Agent にだけ保存する。
- 管理者が上書きをやめたとき、IdManagement は、Agent の規則を空にし、テナントのデフォルトに戻す。
- 上書きがテナントのデフォルトより弱い間、IdManagement は、そのことを警告する。
- 保存が失敗した場合、IdManagement は、失敗を表示し、入力を保持する。

### 評価の記録への案内

#### REQ-IDMANAGEMENT-107 管理画面は Agent の詳細から、その Agent の評価の記録に絞った監査の検索へ案内する

- 管理者が Agent の詳細を開いたとき、IdManagement は、`agent.id` がその Agent の識別子で `event.type` が `ResourceAccessEvaluated` の二つの条件を URL に持つ監査の検索へのリンクを示す。
- リンクを示すとき、IdManagement は、Agent の状態によらず同じ条件を使い、無効化と停止の後にも過去の評価を辿れるようにする。
- **判断**：絞り込みは既存の監査の検索（REQ-AUDIT-005）に任せ、Agent の画面に記録の一覧を複製しない。検索の権限と範囲を一か所に保つためである。

### 登録

#### REQ-IDMANAGEMENT-009 Agent の登録は、指定した `kind` で Agent を作り、`kind` の欠落と未知の値を拒否する

- 管理者が区分 `kind` を指定して Agent を登録したとき、IdManagement は、その区分で Agent を作る。
- `kind` を指定しない登録を要求された場合、IdManagement は、AgentKindRequiredError で拒否し、デフォルト値で補わない。
- 既知のどの値でもない `kind` の登録を要求された場合、IdManagement は、InvalidAgentKindError で拒否し、既知の値へ丸めない。
- **判断**：区分は、実行時にトークンを発行するかを決める（REQ-OAUTH2-050）。補ったり丸めたりすると、管理者が意図しない区分でトークンが発行される。
- **例**：EX-IDMANAGEMENT-009-01、EX-IDMANAGEMENT-009-03

#### REQ-IDMANAGEMENT-073 Agent の登録は、名前を正規化し、同じテナントの責任を負える User か Group だけを所有者に受け付ける

- 管理者が Agent を登録したとき、IdManagement は、`Active` の Agent を作り、テナントの Agent の使用量を一つ増やし、`AgentRegistered` を発行する。
- 管理者が Agent を登録したとき、IdManagement は、ロールを持たない Agent を保存し、応答に `roles` を含めない。
- 管理者が Agent を登録したとき、IdManagement は、名前を前後の空白を除いて保存する。
- 管理者が所有者を指定せずに登録したとき、IdManagement は、登録した管理者を所有者として保存する。
- 前後の空白を除くと空になる名前を指定された場合、IdManagement は、422 と `agent_name_required` で拒否する。
- 同じテナントのほかの Agent と[名前](../data.md#値オブジェクト)が同じ名前を指定された場合、IdManagement は、409 と `agent_name_conflict` で拒否する。
- 管理者が所有者に Group を指定したとき、IdManagement は、同じテナントの人の Group で、`Active` なメンバーが一人以上いるものを受け付ける。
- 所有者に User と Group の両方を指定された場合、IdManagement は、422 と `agent_owner_required` で拒否する。
- 同じテナントの `Active` の User でも、`Active` なメンバーのいる人の Group でもない所有者を指定された場合、IdManagement は、422 と `agent_owner_not_found` で拒否する。
- 登録を拒否した場合、IdManagement は、Agent を作らず、テナントの Agent の使用量を変えない。

### 管理画面での編集

#### REQ-IDMANAGEMENT-110 管理者は Agent の編集画面で基本情報だけを更新する

- 管理者が Agent の編集画面を開いたとき、IdManagement は、名前、説明、トークンの発行に人の承認を求めるか、所有者の編集を一つのフォームに示す。
- 管理者が保存を選んだとき、IdManagement は、変更した項目だけを要求し、成功したら Agent の詳細へ戻って更新したことを一度示す。
- 保存が失敗した場合、IdManagement は、失敗を示し、入力を保持する。
- IdManagement は、編集画面にガードレールを示さない。
- **判断**：ガードレールは、割当とスコープで足りない構成でだけ使う発行の制限である。編集のたびに示すと、設定が必要だと誤解されるので、画面から外して管理 API（[REQ-OAUTH2-077](../../oauth2/features/guardrail.md)）に残し、設定した内容は Agent の詳細（REQ-IDMANAGEMENT-106）で示す。

### 資格情報の束縛と解除

#### REQ-IDMANAGEMENT-103 管理画面は、公開鍵から Agent 用のクライアントを作成して束縛する

- 管理者が資格情報の画面で公開鍵とスコープを指定したとき、IdManagement は、`private_key_jwt`、`client_credentials`、CIBA のグラントを持つ `OAuth2Client` を作成し、その Agent に束縛する。
- 管理者が `PUBLIC KEY` の PEM の RSA か P-256 の公開鍵を指定したとき、IdManagement は、`PS256` か `ES256` の JWK に変換して登録する。
- 管理者が資格情報の画面で鍵の生成を選んだとき、IdManagement は、ブラウザー内で `PS384` 用の 3072 ビット RSA 鍵の組を生成し、秘密鍵を PKCS#8 の PEM としてダウンロードできるようにする。
- 管理者が秘密鍵を保存したことを確認したとき、IdManagement は、生成した公開鍵を登録に使えるようにする。
- IdManagement は、生成した秘密鍵をブラウザーから送信せず、ブラウザーの永続ストレージに保存しない。
- 入力が PEM、JWK、`keys` を持つ JWKS のいずれでもない場合、IdManagement は、クライアントを作成しない。
- 入力が秘密鍵の PEM か、秘密鍵の要素（`d`、`p`、`q`、`dp`、`dq`、`qi`、`k`）を含む場合、IdManagement は、クライアントを作成せず、秘密鍵を貼らないよう案内する。
- 管理者がスコープを選ぶとき、IdManagement は、MCP リソースサーバーに登録したスコープを選択肢に示す。
- クライアントの作成後に束縛が失敗した場合、IdManagement は、作成した `client_id` を束縛の入力欄へ残し、再試行できるようにする。
- **判断**：生成する鍵には、クライアント認証で検証できる `PS384` を用いる。`384` は SHA-384 の出力長を表す。3072 ビット RSA の古典計算機に対する強度の目安は、NIST SP 800-57 Part 1 Rev. 5 の表 2 によると 128 ビットである。
- **判断**：グラントを両方持たせる。Agent の区分は後から変えられ、区分の変更のたびに資格情報を作り直さずに済む。発行の可否は区分が決める（REQ-OAUTH2-050）。

#### REQ-IDMANAGEMENT-074 Agent の資格情報の束縛は、同じテナントの OAuth2Client を一つの Agent にだけ結び、同じ束縛には何もしない

- 管理者が束縛したとき、IdManagement は、Agent に同じテナントの `OAuth2Client` の資格情報を結び、`AgentCredentialBound` を発行する。
- 管理者が束縛を解除したとき、IdManagement は、束縛を消し、`AgentCredentialUnbound` を発行する。
- 管理者が束縛したとき、IdManagement は、`client_id` の前後の空白を除いて、同じテナントの OAuth2Client から探す。
- 管理者が同じ Agent に束縛済みの OAuth2Client を束縛したとき、IdManagement は、成功を返し、イベントを発行しない。
- 管理者が束縛していない OAuth2Client の束縛を解除したとき、IdManagement は、成功を返し、イベントを発行しない。
- Agent が `Killed` の間、管理者が束縛を解除したとき、IdManagement は、束縛を消し、`AgentCredentialUnbound` を発行する。
- 空の `client_id` と、見つからない `client_id` を指定された場合、IdManagement は、422 と `client_not_found` で拒否する。
- 別のテナントの `client_id` を指定された場合、IdManagement は、存在しない `client_id` と同じ OAuth2ClientNotFoundError で拒否し、束縛を作らない。
- ほかの Agent に束縛済みの OAuth2Client を指定された場合、IdManagement は、409 と `agent_client_already_bound` で拒否する。
- `token_endpoint_auth_method` が `private_key_jwt`、`tls_client_auth`、`spiffe_jwt`、`federated_jwt` のいずれでもなく、Client ID Metadata Document の公開クライアントでもない OAuth2Client を指定された場合、IdManagement は、422 と `agent_client_auth_method_not_allowed` で拒否し、束縛を作らない。
- **判断**：Agent の資格情報は、共有シークレットに依らないものに限る（[AIMS00-AGENT-CLIENT-AUTH](../../oauth2/standards.md#ai-identity-management-system)）。束縛した後の認証方式の変更は OAuth2 がトークンの要求ごとに拒否する（REQ-OAUTH2-055）ので、ここでの拒否は誤った構成を作った時点で理由を知らせるためにある。
- **例**：EX-IDMANAGEMENT-074-04、EX-IDMANAGEMENT-074-05、EX-IDMANAGEMENT-074-06

### 更新

#### REQ-IDMANAGEMENT-075 Agent の更新は値が変わった項目だけを記録し、所有者の変更を別に記録する

- 管理者が Agent を更新したとき、IdManagement は、値が変わった項目だけを保存し、`name`、`description`、`kind`、`owner` のうち値が変わった項目だけを `changed_fields` に載せた `AgentUpdated` を発行する。
- 管理者が所有者を変えたとき、IdManagement は、`AgentUpdated` に続けて、変更前と変更後の所有者を載せた `AgentOwnerChanged` を発行する。
- 管理者がどの項目の値も変えない更新を要求した場合、IdManagement は、成功を返し、`updated_at` を進めず、イベントを発行しない。
- 前後の空白を除くと空になる所有者か、User と Group の両方を指定された場合、IdManagement は、422 と `agent_owner_required` で拒否し、Agent を変えない。
- 同じテナントのほかの Agent と[名前](../data.md#値オブジェクト)が同じ名前へ変える更新を要求された場合、IdManagement は、409 と `agent_name_conflict` で拒否し、Agent を変えない。

### 無効化と再有効化

#### REQ-IDMANAGEMENT-076 Agent の無効化と再有効化は状態が変わったときに記録する

- 管理者が `Active` の Agent を無効化したとき、IdManagement は、Agent を `Disabled` にし、`AgentDisabled` を発行する。
- 管理者が `Disabled` の Agent の再有効化を要求し、所有者が `Active` のとき、IdManagement は、Agent を `Active` に戻し、`AgentEnabled` を発行する。
- 管理者が `Disabled` の Agent の無効化を再度要求したとき、IdManagement は、`disabled_at` と `updated_at` を保ち、`AgentDisabled` を発行せず、保存した無効化時刻で失効を再試行する。
- 管理者が `Active` の Agent の再有効化を要求し、所有者が `Active` のとき、IdManagement は、成功を返し、`updated_at` を保ち、`AgentEnabled` を発行しない。
- **判断**：管理 API の失効の失敗は無効化の確定後に発生し得る。最初の無効化時刻で再試行すると、失効済みのエポックを進めずに未反映の失効を回収できる。[アクセスレビューの適用](../../identity-governance/features/access-review.md#worker-による期限後の適用)は、適用した時刻まで資格情報を失効させる。
- **例**：EX-IDMANAGEMENT-076-01、EX-IDMANAGEMENT-076-02

#### REQ-IDMANAGEMENT-082 責任を負える所有者のいない Agent の再有効化は拒否する

- 所有者の User が同じテナントの `Active` でないか、所有者の Group に `Active` なメンバーがいない Agent の再有効化を要求された場合、IdManagement は、409 と `agent_owner_inactive` で拒否し、Agent を変えず、イベントを発行しない。
- **判断**：所有者の停止に伴う無効化（REQ-IDMANAGEMENT-081）を、再有効化ですぐに打ち消せないようにする。所有者を `Active` に戻すか、責任を負える別の所有者へ変えてから再有効化する。
- **例**：EX-IDMANAGEMENT-082-01

### 所有者の停止に伴う無効化

#### REQ-IDMANAGEMENT-081 所有者の User が止まると、その User が所有する Agent を無効化する

- 所有者の User を無効化する、削除を予約する、または完全削除したとき、IdManagement は、その User が所有する `Active` の Agent をすべて `Disabled` にし、Agent ごとに `AgentDisabled` を発行する。
- 管理 API、ライフサイクルワークフロー、SCIM の取り込み、期限切れの削除予約の自動の完全削除のどの経路で所有者の User を止めたとき、IdManagement は、その User が所有する `Active` の Agent をすべて `Disabled` にする。
- 所有者の User を止めたとき、IdManagement は、`Disabled` と `Killed` の Agent を変えない。
- 所有者の User が `Disabled` の間、その User をもう一度無効化したとき、IdManagement は、User を変えず、残っている `Active` の Agent を無効化する。
- 所有者の User が削除予約中の間、その User の削除をもう一度予約したとき、IdManagement は、User を変えず、残っている `Active` の Agent を無効化する。
- 所有者の User を再有効化または復元したとき、IdManagement は、Agent を `Disabled` のまま残す。
- 所有者の Group のメンバーが止まるか、Group から外れるか、Group が削除されたとき、IdManagement は、Agent の `status` を変えず、発行の可否の判定を OAuth2（REQ-OAUTH2-046）に任せる。
- **判断**：Group の所有者は、発行のたびに現在のメンバーで判定する。動的グループの所属の変化はイベントを発行しないので、変化を契機にした無効化では取りこぼす。
- **判断**：すべての Agent に所有者を求めるのは、誰も責任を持たない非人間のアイデンティティを残さないためである。所有者が組織を去った後も Agent が動き続けると、その判断が成り立たない。
- **判断**：所有者の再開で Agent を自動で再開しない。所有者の停止より前から止めていた Agent まで再開してしまうからである。
- **判断**：伝播は User の確定とは別に行う。途中で失敗したときは、同じ操作の再実行で残った Agent を回収する。
- **例**：EX-IDMANAGEMENT-081-01、EX-IDMANAGEMENT-081-02、EX-IDMANAGEMENT-081-03、EX-IDMANAGEMENT-081-04、EX-IDMANAGEMENT-081-05

### 停止

#### REQ-IDMANAGEMENT-077 停止した Agent の更新、無効化、再有効化、停止、束縛は拒否する

- 管理者が `Active` または `Disabled` の Agent を停止したとき、IdManagement は、Agent を `Killed` にし、`AgentKilled` を発行する。
- Agent が `Killed` の間、更新、無効化、再有効化、停止、資格情報の束縛を要求されたとき、IdManagement は、409 と `agent_killed` で拒否し、Agent を変えず、イベントを発行しない。

### 削除

#### REQ-IDMANAGEMENT-078 Agent の削除は束縛ごと記録を消し、停止した Agent の削除は拒否する

- 管理者が Agent を削除したとき、IdManagement は、Agent の記録と、その Agent の資格情報の束縛を消し、テナントの Agent の使用量を一つ減らし、`AgentDeleted` を発行する。
- `Killed` の Agent の削除を要求された場合、IdManagement は、409 と `agent_killed` で拒否し、記録を残す。
- 削除した Agent、存在しない Agent、別のテナントの Agent を対象とする参照、更新、無効化、再有効化、停止、削除、束縛、束縛の解除を要求された場合、IdManagement は、404 と `agent_not_found` で拒否する。
- **判断**：緊急停止の経緯と残っている束縛を棚卸しで確かめられるようにする。理由は[緊急停止した Agent の記録を残す](../decisions.md#緊急停止した-agent-の記録を残す)を参照。
- **例**：EX-IDMANAGEMENT-078-01、EX-IDMANAGEMENT-078-02

### 棚卸し

#### REQ-IDMANAGEMENT-094 Agent の棚卸しは、所有者不在、休眠、未束縛の所見を Agent ごとに返す

- 管理者が棚卸しを要求したとき、IdManagement は、テナントのすべての Agent について、所有者の状態、最終のトークン発行時刻、存在しない束縛先のクライアント、次の表の所見を返す。

| 所見 | 条件 |
| --- | --- |
| `owner_missing` | 所有者が同じテナントに存在しないか、User なら `Active` でなく、Group なら `Active` なメンバーがいない |
| `dormant` | Agent が `Active` で、登録の時刻と最終のトークン発行時刻のうち新しい方から `dormant_days` 日を過ぎている |
| `unbound` | 束縛した `OAuth2Client` が一つもないか、束縛先のクライアントが存在しない |

- 最終のトークン発行時刻を決めるとき、IdManagement は、その Agent を `agentId` に持つ `AccessTokenIssued` と `TokenExchanged` の監査の記録のうち、最新の発生時刻を使う。
- 所見を指定した棚卸しを要求されたとき、IdManagement は、その所見を持つ Agent だけを返す。
- `dormant_days` を指定しない棚卸しを要求されたとき、IdManagement は、90 日として判定する。
- `dormant_days` が 1 から 365 の範囲にないか、未知の所見を指定された場合、IdManagement は、400 と `invalid_request` で拒否する。
- 管理者が棚卸しを要求したとき、IdManagement は、各 Agent に[確認した外部の観測](agent-observation.md)を添え、確認していない観測を添えない。
- 所有者、束縛先のクライアント、監査の記録、確認した観測のどれかを読めない場合、IdManagement は、所見を欠いた一覧を返さずに要求を失敗させる。
- **判断**：`Disabled` と `Killed` の Agent は休眠にしない。止めた Agent が使われないのは運用の結果であり、棚卸しが見つけたいのは動けるのに使われていない Agent だからである。
- **判断**：`dormant_days` の上限は、成功の監査の保持期間（365 日）に合わせる。それより長い期間の発行は記録が消えているので判定できない。
- **判断**：棚卸しは Agent、User、監査を読んで組み立てるだけで、状態を持たない。所見が Agent の第二の正本にならないようにするためである。

### 管理コンソールでの認証用クライアントの選択

#### REQ-IDMANAGEMENT-104 管理画面は認証用クライアントの新規作成と既存利用を代替手段として示す

- 管理者が Agent の資格情報を管理するとき、IdManagement は、新規作成と既存クライアントの利用を選択できるようにし、選んだ手段の入力だけを表示する。
- 管理者が新規作成を選んだとき、IdManagement は、「公開鍵を使う」、「SPIFFE ID を使う」、「OIDC のワークロード ID を使う」を同列の手段として示す。
- 管理者が公開鍵を使うとき、IdManagement は、公開鍵の貼り付け、ブラウザーでの生成、JWKS の URL からの取得を選べるようにし、どれでも `private_key_jwt` のクライアントを作成する。
- 管理者が JWKS の URL から取得すると選んだとき、IdManagement は、`jwks_uri` を持つ `private_key_jwt` のクライアントを作成し、公開鍵の貼り付けを求めない。
- 管理者が SPIFFE ID を使うとき、IdManagement は、SPIFFE ID（`*` を含むパターンでもよい）を求め、そのトラストドメインの `enabled` の `spiffe` の信頼設定を、検証に使うワークロード ID 発行元として示す。
- 管理者が SPIFFE ID で作成を要求したとき、IdManagement は、`spiffe_jwt` のクライアント、Agent への束縛、そのトラストドメインの信頼設定への SPIFFE ID での関連付けを、この順に同じ送信で作る。
- SPIFFE ID のトラストドメインに `enabled` の `spiffe` の信頼設定がない間、IdManagement は、信頼設定の登録の画面への案内を示し、作成を受け付けない。
- クライアントを作成したとき、IdManagement は、作成した `client_id` と Agent への束縛の結果を、管理者が次の操作を始めるまで表示する。
- 作成後の束縛が失敗した場合、IdManagement は、作成済みの `client_id` を保持し、クライアントを再作成せず束縛だけを再試行できるようにする。
- 管理者が OIDC のワークロード ID を使うとき、IdManagement は、`enabled` の `oidc` の信頼設定からワークロード ID 発行元を一つ選ばせ、その発行者の `sub` に一致させる主体のパターンを求める。
- 管理者が OIDC のワークロード ID で作成を要求したとき、IdManagement は、`federated_jwt` のクライアント、Agent への束縛、選んだ信頼設定への主体のパターンでの関連付けを、この順に同じ送信で作る。
- `enabled` の `oidc` の信頼設定がテナントにない間、IdManagement は、信頼設定の登録の画面への案内を示し、OIDC のワークロード ID での作成を受け付けない。
- SPIFFE ID または OIDC のワークロード ID での作成の途中の段階が失敗した場合、IdManagement は、完了した段階の結果を保持し、再試行でクライアントを作り直さず、失敗した段階から続ける。
- Agent の関連付けを示すとき、IdManagement は、`oidc` の信頼設定への関連付けが、`federated_jwt` のクライアントの認証と、鍵で認証したクライアントの Token Exchange の両方に使われることを説明する。
- **判断**：鍵を持たずに認証できるのは `spiffe_jwt` と `federated_jwt` のクライアントである。Token Exchange の `subject_token` は要求するクライアント自身の認証を別に求める（REQ-WORKLOADIDENTITY-001）ので、資格情報の画面では示さない。
- **判断**：Okta の SPIFFE の資格情報と同じく、管理者には SPIFFE ID だけを求め、信頼設定はトラストドメインから決める。信頼設定は複数の Agent で共有する設定なので、資格情報の画面では作らず、専用の画面で登録させる。
- 紐付け済みの資格情報を一覧するとき、IdManagement は、資格情報ごとに `client_id`、認証方式、最終のトークン発行時刻と、次の表の内容を示す。

| 認証方式 | 示す内容 |
| --- | --- |
| `private_key_jwt`、公開鍵の登録 | 鍵ごとの、`kid` を持つ鍵の `kid` と RFC 7638 の SHA-256 サムプリント |
| `private_key_jwt`、JWKS の URL の登録 | JWKS の URL |
| `spiffe_jwt` | Agent の `spiffe` の信頼設定への関連付けの SPIFFE ID と、ワークロード ID 発行元の名前 |
| `federated_jwt` | Agent の `oidc` の信頼設定への関連付けの主体のパターンと、ワークロード ID 発行元の名前 |

- 最終のトークン発行の記録がない場合、IdManagement は、使用の記録がないことを示す。
- 資格情報の内容を読み取れなかった場合、IdManagement は、失敗と再試行を示し、`client_id` の一覧と解除を使えるままにする。
- 資格情報の ID を示すとき、IdManagement は、それが認証用クライアントの `client_id` であり、Agent ID、秘密鍵、シークレットとは異なることを説明する。
- 管理者が ID のコピーを要求したとき、IdManagement は、クリップボードへの書き込みが完了してから成功を表示する。
- クリップボードへ ID を書き込めなかった場合、IdManagement は、コピーの失敗を表示する。

#### REQ-IDMANAGEMENT-105 管理画面はエージェントの登録で認証を同時に準備する

- 管理者がエージェントの登録で公開鍵を使うとき、IdManagement は、REQ-IDMANAGEMENT-104 と同じ三つの渡し方を示し、エージェントの登録、認証用クライアントの作成、紐付けを同じ送信で行う。
- 管理者がエージェントの登録で鍵を生成するとき、IdManagement は、REQ-IDMANAGEMENT-103 と同じ生成と保存の手順を使う。
- 管理者がエージェントの登録で認証の方法を選ぶとき、IdManagement は、クライアント ID メタデータ文書の URL、ワークロード ID、公開鍵、後で設定する、を同列の選択肢として示す。
- 管理者がクライアント ID メタデータ文書の URL を使うとき、IdManagement は、URL の欄と、Claude Code と Codex の公開元が示す URL をその欄に入れるボタンを示し、エージェント、その URL を `client_id` とするクライアント（[REQ-OAUTH2-118](../../oauth2/features/client.md)）、紐付けを、この順に同じ送信で作る。
- 管理者がクライアント ID メタデータ文書の URL を選んでいる間、IdManagement は、エージェントがサインインしたユーザーの代理でだけ動き、自分の ID ではトークンを得られないことを示す。
- https でない URL を入力した場合、IdManagement は、送信を受け付けない。
- 管理者が認証の方法を選んでいる間、IdManagement は、その方法の入力だけを、選んだ選択肢の直下に示す。
- 管理者がエージェントの登録でワークロード ID を使うとき、IdManagement は、`enabled` の信頼設定を一つ選ばせ、REQ-IDMANAGEMENT-119 のとおりに主体のパターンを決め、エージェント、クライアント（`spiffe` の信頼設定では `spiffe_jwt`、`oidc` では `federated_jwt`）、紐付け、選んだ信頼設定への関連付けを、この順に同じ送信で作る。
- エージェントの登録では、IdManagement は、信頼設定を作らず、変更しない。
- `enabled` の信頼設定がテナントにない間、IdManagement は、信頼設定の登録の画面への案内を示し、ワークロード ID での登録を受け付けない。
- 管理者が認証を「後で設定する」としたとき、IdManagement は、エージェントだけを登録し、認証用クライアントを作成しない。
- 管理画面で区分 `kind` を示すとき、IdManagement は、区分の名前ではなく「トークンの発行に人の承認を求める」のオンとオフで示し、オンを `supervised`、オフを `autonomous` として保存する。
- 管理者がエージェントを登録するとき、IdManagement は、「トークンの発行に人の承認を求める」をオフの初期値で示す。
- クライアント ID メタデータ文書の URL を選んでいる間、IdManagement は、「トークンの発行に人の承認を求める」を示さず、`autonomous` で登録する。
- **判断**：「自律」と「監督下」は、ユーザーの代理で動くかどうかと誤解されるので、画面では区分が決める結果だけを示す。クライアント ID メタデータ文書のクライアントは自分の ID でトークンを得られず、区分が結果を変えない。
- 管理者がエージェントを登録するとき、IdManagement は、所有者として User か Group の一方を選べるようにする。
- 管理者がエージェントを登録するとき、IdManagement は、MCP サーバーの選択と Agent 固有のガードレールを示さない。
- 登録が完了したとき、IdManagement は、MCP サーバーを割り当てる画面（REQ-IDMANAGEMENT-120）への導線を示す。
- **判断**：割当は登録したエージェントの詳細で行う。登録で選ばせて割当を作らないと、選んだだけで使えると誤解されるためである。
- 登録の途中の段階が失敗した場合、IdManagement は、完了した段階の結果を保持し、再試行でエージェントとクライアントを作り直さず、失敗した段階から続ける。
- 登録が完了したとき、IdManagement は、client_id、トークンエンドポイント、クライアントの認証方式、スコープを省略してよいことを、エージェントを動かす環境に設定する値として一か所にまとめて示し、エージェント ID の転記を求めない。
- クライアント ID メタデータ文書の URL での登録が完了したとき、IdManagement は、環境に設定する値がないことを示す。
- 管理者が認証用クライアントを持つ Agent の詳細を開いたとき、IdManagement は、client_id とトークンエンドポイントを、エージェントを動かす環境に設定する値として一か所にまとめて示す。
- 管理者が登録の内容を入力している間、IdManagement は、作るエージェントと認証の方法を一文の要約で示す。
- **判断**：画面が既存の登録、作成、紐付けの API を順に呼ぶ。三つのモジュールにまたがる複合の API は新しい組み立て地点を要し、部分失敗の扱いは REQ-IDMANAGEMENT-104 と同じで足りるためである。

#### REQ-IDMANAGEMENT-118 エージェントの登録の発行元のプリセットは、同じ発行元の有効な信頼設定を使い、なければデフォルト値で作る (superseded by REQ-IDMANAGEMENT-119)

主体の組み立ては REQ-IDMANAGEMENT-119 に、信頼設定のデフォルト値は REQ-WORKLOADIDENTITY-025 に移した。
エージェントの登録は信頼設定を作らない（REQ-IDMANAGEMENT-105）。

#### REQ-IDMANAGEMENT-119 エージェントの登録は、選んだ信頼設定の発行元の形式で主体のパターンを組み立てる

- 管理者がエージェントの登録で `oidc` の信頼設定を選んだとき、IdManagement は、主体の形式として GitHub Actions、GitLab CI、Kubernetes、直接入力を示し、次の表の入力を求める。
- 管理者が `spiffe` の信頼設定を選んだとき、IdManagement は、SPIFFE ID の入力だけを求める。

| 形式 | 入力 | 主体のパターン |
| --- | --- | --- |
| GitHub Actions、ブランチ | リポジトリ（`<所有者>/<リポジトリ>`）、所有者 ID、リポジトリ ID、ブランチ | `repo:<所有者>@<所有者 ID>/<リポジトリ>@<リポジトリ ID>:ref:refs/heads/<ブランチ>` |
| GitHub Actions、environment | リポジトリ（`<所有者>/<リポジトリ>`）、所有者 ID、リポジトリ ID、environment | `repo:<所有者>@<所有者 ID>/<リポジトリ>@<リポジトリ ID>:environment:<environment>` |
| GitLab CI | プロジェクトのパス、ブランチ | `project_path:<プロジェクトのパス>:ref_type:branch:ref:<ブランチ>` |
| Kubernetes | 名前空間、サービスアカウント | `system:serviceaccount:<名前空間>:<サービスアカウント>` |
| 直接入力 | 主体のパターン | 入力のとおり |
| SPIFFE | SPIFFE ID | 入力の SPIFFE ID |

- 信頼設定の発行者が `https://token.actions.githubusercontent.com` か `https://gitlab.com` であるとき、IdManagement は、GitHub Actions か GitLab CI の形式を初期値にする。
- 信頼設定の発行者がそのほかであるとき、IdManagement は、直接入力を初期値にする。
- SPIFFE ID のトラストドメインが選んだ信頼設定と一致しない場合、IdManagement は、送信を受け付けない。
- 管理者が GitHub Actions の形式で ID の取得を選んだとき、IdManagement は、入力したリポジトリの名前、所有者 ID、リポジトリ ID を [REQ-WORKLOADIDENTITY-027](../../workloadidentity/features/trust-configuration.md) の結果で埋める。
- 信頼設定の発行者が `https://token.actions.githubusercontent.com` でないとき、IdManagement は、ID の取得を示さず、二つの ID を入力させる。
- ID を取得できない場合、IdManagement は、非公開のリポジトリでは取得できないことと ID を得る手順を示し、二つの ID を入力させる。
- 管理者がリポジトリを変えたとき、IdManagement は、所有者 ID とリポジトリ ID を空に戻す。
- 所有者 ID とリポジトリ ID が正の整数でない場合、IdManagement は、送信を受け付けない。
- GitHub Actions、GitLab CI、Kubernetes の形式で、主体のパターンを組み立てる入力が空か、`*`、`?`、`[`、`\`、`:`、空白を含む場合、IdManagement は、送信を受け付けない。
- **判断**：組み立てる主体はワイルドカードを含まない完全一致にする。`:` は主体の区切りであり、ほかの部分の条件を書き換えられるためである。ブランチとプロジェクトのパスの `/` は受け付ける。
- 管理者が形式ごとの入力を終えたとき、IdManagement は、組み立てた主体のパターンを示す。
- 管理者が GitHub Actions の形式を選んでいる間、IdManagement は、ID を含む主体の形式が 2026-07-15 以降に作られたリポジトリのデフォルトであり、それより前のリポジトリでは `use_immutable_subject` の opt-in が要ること、environment を参照する job はブランチの条件に一致しないことを示す。
- 管理者が GitLab CI の形式を選んでいる間、IdManagement は、ID トークンの有効期間が job のタイムアウトであり、信頼設定の最大有効期間を超えるトークンは拒否されることを示す。
- 直接入力以外の形式で登録が完了したとき、IdManagement は、環境に設定する値に加え、GitHub Actions では workflow、GitLab CI では `.gitlab-ci.yml`、Kubernetes では投影ボリューム、SPIFFE では JWT-SVID の audience の、`aud` をテナントの発行者識別子にしてトークンを得て `client_credentials` で要求する例を示す。
- **判断**：GitHub Actions の主体は ID を含む形式だけを組み立てる。名前だけの形式は、同じ名前で作り直したリポジトリや改名後の別のリポジトリに一致し、名前の部分のワイルドカードは別の所有者にも一致するためである。
- **判断**：信頼設定は複数の Agent が共有するので、登録画面からは作らない。個別の登録の副作用で、ほかの Agent の認証の前提を変えないためである。

## セキュリティ上の考慮

| 観点 | 内容 |
| --- | --- |
| トークンの発行 | `Active` 以外の Agent には新しいトークンを発行しない。判定は束縛した `OAuth2Client` のトークンの発行の境界で行い、判定に曖昧さがあれば発行しない側へ倒す |
| テナント境界 | 束縛できるのは同じテナントの `OAuth2Client` だけである。別のテナントの `client_id` は、存在しないものと区別できない応答で拒否する |
| 認可 | Agent の操作は `agents:*` のスコープで認可する。規則は[管理 API の認可](admin-access.md)が定める |

## 実現方式

この機能の設計のうち、ほかの文書が扱う内容は次のとおりである。

- 設計判断：規則の判断の欄と、モジュールの[設計判断](../decisions.md)に置く
- データ設計：モジュールの[データ](../data.md)に従う
- リスク：この機能に固有の既知の欠陥はない

### アーキテクチャ

| 構成要素 | 責務 | 依存先 |
| --- | --- | --- |
| 管理者のユースケース | 登録、更新、束縛と解除、無効化と再有効化、停止、削除。所有者の検証と、テナントの Agent の使用量の増減 | `AgentRepository`、`UserRepository`（所有者の検証）、`OAuth2` の `OAuth2Client` の読み取り、テナントのリソース上限 |
| 所有者の停止に伴う無効化 | 止めた User が所有する `Active` の Agent を `Disabled` にし、`AgentDisabled` を発行する | `AgentRepository` |
| 棚卸し | Agent、所有者、束縛先、最終のトークン発行、確認した観測を読み、所見を計算する。状態を持たない | `AgentRepository`、`UserRepository`、`ClientLookup`、`AgentObservationRepository`、`AgentActivityReader`（組み立ての地点が `Audit` の検索属性 `agent.id` の読み取りを渡す） |
| 管理 API のハンドラー | 管理者の認可、入力の変換、応答の型への変換 | 管理者のユースケース |

Agent のトークンの発行の可否は、この機能ではなく `OAuth2` が、束縛した `OAuth2Client` のトークンの発行の境界で Agent の状態を読んで判定する。

所有者の停止に伴う無効化は、User のユースケース（無効化、削除の予約、完全削除）が User を確定した後に呼ぶ。
User を止める経路は、管理 API、ライフサイクルワークフロー、SCIM の取り込みのどれも User のユースケースを通るので、無効化はどの経路でも同じように起きる。
経路と組み立ては、モジュールの[アーキテクチャ](../application.md#ほかのモジュールからの-user-の停止)が扱う。

### 信頼性

所有者の停止に伴う無効化は、User の保存と同じトランザクションにしない。

| 失敗の状況 | 結果 | 回収の方法 |
| --- | --- | --- |
| User を保存した後、Agent の無効化の途中で失敗する | User は止まり、一部の Agent が `Active` のまま残る。操作はエラーを返す | 同じ操作を再実行する。止まっている User への無効化と削除の予約は、User を変えずに残った `Active` の Agent だけを無効化する |
| 完全削除で、Agent の無効化の途中で失敗する | 完全削除は Agent の無効化を User の Tombstone より先に行うので、User は残り、一部の Agent が `Active` のまま残る。操作はエラーを返す | 完全削除を再実行する |
