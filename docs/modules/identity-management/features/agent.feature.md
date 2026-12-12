# Feature: エージェントの例

## Rule: REQ-IDMANAGEMENT-009 Agent の登録は、指定した `kind` で Agent を作り、`kind` の欠落と未知の値を拒否する

### Example: EX-IDMANAGEMENT-009-01 通常経路

- Given ロール=["admin"] のユーザー "operator" が管理画面のエージェント一覧を開いている
- When 管理者 "operator" がエージェント "batch-agent" を `kind` を指定して登録する
- Then エージェント "batch-agent" が指定した区分で登録される

### Scenario Outline: 条件ごとの結果

- Given ロール=["admin"] のユーザー "operator" が管理画面のエージェント一覧を開いている
- When 管理者 "operator" がエージェント "batch-agent" を `kind` を指定して登録する
- But <condition>
- Then <result>
- And <result_2>

#### Examples:

  | example_id | condition | result | result_2 |
  | --- | --- | --- | --- |
  | EX-IDMANAGEMENT-009-02 | `kind` を指定しない | エラー "AgentKindRequiredError" | 区分は実行時のトークン発行可否を決めるため、デフォルト値で補わない (REQ-OAUTH2-050) |
  | EX-IDMANAGEMENT-009-03 | `kind` が既知のどの値でもない | エラー "InvalidAgentKindError" | 既知の値へ丸めない |

## Rule: REQ-IDMANAGEMENT-073 Agent の登録は、名前を正規化し、同じテナントの `Active` の User だけを所有者に受け付ける

### Example: EX-IDMANAGEMENT-073-01 所有者を省いた登録

- When 管理者 "operator" が所有者を指定せずに Agent を登録する
- Then Agent の所有者は "operator" である

### Example: EX-IDMANAGEMENT-073-02 無効化された所有者

- Given ユーザー "alice" は `Disabled` である
- When 管理者が所有者を "alice" として Agent を登録する
- Then 登録は `agent_owner_not_found` で拒否され、Agent は作られない

### Example: EX-IDMANAGEMENT-073-03 大文字と小文字だけが異なる名前

- Given テナントに名前 "deploy-bot" の Agent がある
- When 管理者が名前 "Deploy-Bot" の Agent を登録する
- Then 登録は `agent_name_conflict` で拒否される

## Rule: REQ-IDMANAGEMENT-074 Agent の資格情報の束縛は、同じテナントの OAuth2Client を一つの Agent にだけ結び、同じ束縛には何もしない

### Example: EX-IDMANAGEMENT-074-01 ほかの Agent に束縛済みの OAuth2Client

- Given OAuth2Client "svc_client" は Agent "deploy-bot" に束縛されている
- When 管理者が "svc_client" を Agent "report-bot" に束縛する
- Then 束縛は `agent_client_already_bound` で拒否され、"report-bot" に束縛は増えない

### Example: EX-IDMANAGEMENT-074-02 同じ束縛の繰り返し

- Given OAuth2Client "svc_client" は Agent "deploy-bot" に束縛されている
- When 管理者が "svc_client" を "deploy-bot" にもう一度束縛する
- Then 操作は成功し、`AgentCredentialBound` は再発行されない

### Example: EX-IDMANAGEMENT-074-03 停止した Agent の束縛の解除

- Given Agent "deploy-bot" は `Killed` であり、"svc_client" が束縛されている
- When 管理者が "svc_client" の束縛を解除する
- Then 束縛は解除され、`AgentCredentialUnbound` が発行される

### Example: EX-IDMANAGEMENT-074-04 通常経路

- Given ロール=["admin"] のユーザー "operator" がエージェント "batch-agent" を登録している
- When 管理者 "operator" がエージェント "batch-agent" にクライアント資格情報をバインドする
- Then クライアント資格情報がバインドされる

### Example: EX-IDMANAGEMENT-074-05 別テナントのクライアント資格情報をバインドする

- Given ロール=["admin"] のユーザー "operator" がテナント "acme" にエージェント "batch-agent" を登録している
- When 管理者 "operator" がエージェント "batch-agent" にクライアント資格情報をバインドする
- But テナント "default" の `client_id` を指定する
- Then エラー "OAuth2ClientNotFoundError"
- And 応答は存在しない `client_id` を指定したときと同じである
- And エージェント "batch-agent" にクライアント資格情報は関連付けられない

### Example: EX-IDMANAGEMENT-074-06 共有シークレットで認証するクライアントをバインドする

- Given ロール=["admin"] のユーザー "operator" がエージェント "batch-agent" を登録している
- When 管理者 "operator" がエージェント "batch-agent" にクライアント資格情報をバインドする
- But `token_endpoint_auth_method` が `client_secret_basic` のクライアントの `client_id` を指定する
- Then エラー "AgentClientAuthMethodNotAllowedError"
- And エージェント "batch-agent" にクライアント資格情報は関連付けられず、"AgentCredentialBound" は発行されない

## Rule: REQ-IDMANAGEMENT-075 Agent の更新は値が変わった項目だけを記録し、所有者の変更を別に記録する

### Example: EX-IDMANAGEMENT-075-01 所有者の変更

- Given Agent "deploy-bot" の所有者は "operator" である
- When 管理者が所有者を "user_new" に変える
- Then `AgentUpdated` の `changed_fields` は ["owner_sub"] であり、続けて変更前 "operator"、変更後 "user_new" の `AgentOwnerChanged` が発行される

### Example: EX-IDMANAGEMENT-075-02 何も変わらない更新

- When 管理者が Agent "deploy-bot" の現在と同じ名前を指定して更新する
- Then 更新は成功し、`updated_at` は変わらず、イベントは発行されない

## Rule: REQ-IDMANAGEMENT-076 Agent の無効化と再有効化は状態が変わったときに記録する

### Example: EX-IDMANAGEMENT-076-01 無効化済みの Agent の無効化

- Given Agent "deploy-bot" は `Disabled` である
- When 管理者が後の時刻に "deploy-bot" を無効化する
- Then `disabled_at` と `updated_at` は変わらず、`AgentDisabled` は発行されない
- And 失効は元の `disabled_at` で再試行される

### Example: EX-IDMANAGEMENT-076-02 通常経路

- Given ロール=["admin"] のユーザー "operator" がエージェント "batch-agent" を登録している
- When 管理者 "operator" がエージェント "batch-agent" を無効化する
- Then エージェントは無効状態になる
- When 管理者 "operator" がエージェント "batch-agent" を再有効化する
- Then エージェント一覧に "batch-agent" が表示される

## Rule: REQ-IDMANAGEMENT-077 停止した Agent の更新、無効化、再有効化、停止、束縛は拒否する

### Example: EX-IDMANAGEMENT-077-01 停止した Agent の再有効化

- Given Agent "deploy-bot" は `Killed` である
- When 管理者が "deploy-bot" を再有効化する
- Then 操作は `agent_killed` で拒否され、"deploy-bot" は `Killed` のままである

### Example: EX-IDMANAGEMENT-077-02 停止した Agent の停止

- Given Agent "deploy-bot" は `Killed` である
- When 管理者が "deploy-bot" を停止する
- Then 操作は `agent_killed` で拒否され、`AgentKilled` は再発行されない

## Rule: REQ-IDMANAGEMENT-078 Agent の削除は束縛ごと記録を消し、停止した Agent の削除は拒否する

### Example: EX-IDMANAGEMENT-078-01 束縛を持つ Agent の削除

- Given Agent "deploy-bot" には "svc_client" が束縛されている
- When 管理者が "deploy-bot" を削除する
- Then "deploy-bot" は存在せず、"svc_client" はどの Agent にも束縛されておらず、Agent の使用量は一つ減る

### Example: EX-IDMANAGEMENT-078-02 停止した Agent の削除

- Given Agent "deploy-bot" は `Killed` である
- When 管理者が "deploy-bot" を削除する
- Then 削除は `agent_killed` で拒否され、"deploy-bot" は残る

## Rule: REQ-IDMANAGEMENT-082 所有者の User が `Active` でない Agent の再有効化は拒否する

### Example: EX-IDMANAGEMENT-082-01 所有者が無効化された Agent の再有効化

- Given Agent "deploy-bot" の所有者 "alice" は `Disabled` であり、"deploy-bot" は `Disabled` である
- When 管理者が "deploy-bot" を再有効化する
- Then 操作は `agent_owner_inactive` で拒否され、"deploy-bot" は `Disabled` のままである

## Rule: REQ-IDMANAGEMENT-081 所有者の User が止まると、その User が所有する Agent を無効化する

### Example: EX-IDMANAGEMENT-081-01 管理者による所有者の無効化

- Given ユーザー "alice" は `Active` の Agent "deploy-bot" と `Killed` の Agent "old-bot" を所有する
- When 管理者が "alice" を無効化する
- Then "deploy-bot" は `Disabled` になり、`AgentDisabled` が発行される
- And "old-bot" は `Killed` のままである

### Example: EX-IDMANAGEMENT-081-02 ライフサイクルワークフローによる所有者の無効化

- Given ユーザー "alice" は `Active` の Agent "deploy-bot" を所有する
- When ライフサイクルワークフローの `disable_user` の手順が "alice" を無効化する
- Then "alice" は `Disabled` になり、`UserDisabled` が発行される
- And "deploy-bot" は `Disabled` になる

### Example: EX-IDMANAGEMENT-081-03 SCIM による所有者の無効化

- Given ユーザー "alice" は `Active` の Agent "deploy-bot" を所有する
- When SCIM の取り込みが "alice" を `active=false` にする
- Then "alice" は `Disabled` になり、`UserDisabled` が発行される
- And "deploy-bot" は `Disabled` になる

### Example: EX-IDMANAGEMENT-081-04 所有者の削除の予約と再開

- Given ユーザー "alice" は `Active` の Agent "deploy-bot" を所有する
- When 管理者が "alice" の削除を予約する
- Then "deploy-bot" は `Disabled` になる
- When 管理者が "alice" を復元する
- Then "deploy-bot" は `Disabled` のままである

### Example: EX-IDMANAGEMENT-081-05 止まっている所有者への再実行

- Given ユーザー "alice" は `Disabled` であり、`Active` の Agent "deploy-bot" と `Disabled` の Agent "old-bot" を所有する
- When 管理者が "alice" を無効化する
- Then "alice" は `Disabled` のままで、`UserDisabled` は発行されない
- And "deploy-bot" は `Disabled` になり、`AgentDisabled` が "deploy-bot" についてだけ発行される
