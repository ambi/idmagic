# Feature: 関係の判定の例

## Rule: REQ-AUTHORIZATION-004 代行するエージェントは主体と自身の双方が関係を持つときだけ許可される

### Scenario Outline: 主体、代行者、スコープ、テナント境界から許可を決める

- Given 代行されるユーザーが接続先と求めるスコープを含む割当を <subject_relation>
- And エージェント自身が同じ条件を満たす割当を <actor_relation>
- And 代行チェーン上の <chain_status>
- And 呼び出し元が必要とするスコープが提示トークンのスコープ集合に <scope>
- And 主体と全 actor は同じ <tenant_boundary> に属する
- When エージェントが自身を代行チェーンに載せて CheckAccess を呼ぶ
- Then 主体・全 actor・スコープ・テナントのすべてを満たしたときにだけ <decision>
- And 判定はエージェントが代行するユーザーの権限を超えない

#### Examples: Decision table (Unique)

  | example_id | subject_relation | actor_relation | chain_status | scope | tenant_boundary | decision |
  | --- | --- | --- | --- | --- | --- | --- |
  | EX-AUTHORIZATION-004-01 | 持つ | 持つ | プリンシパルはすべて有効である | 含まれる | テナント | 許可する |
  | EX-AUTHORIZATION-004-02 | 持つ | 持たない | プリンシパルはすべて有効である | 含まれる | テナント | 許可しない |
  | EX-AUTHORIZATION-004-03 | 持つ | 持つ | いずれかのプリンシパルが有効でない、または状態を解決できない | 含まれる | テナント | 許可しない |
  | EX-AUTHORIZATION-004-04 | 持つ | 持つ | プリンシパルはすべて有効である | 含まれない | テナント | 許可しない |

## Rule: REQ-AUTHORIZATION-005 判定不能はフェイルクローズで不許可になる

### Example: EX-AUTHORIZATION-005-01 通常経路

- When 呼び出し元が CheckAccess を呼ぶ
- Then いずれの場合も許可へ退避せず、拒否した規則名を結果に残す

### Scenario Outline: 条件ごとの結果

- When 呼び出し元が CheckAccess を呼ぶ
- But <condition>
- Then <result>

#### Examples:

  | example_id | condition | result |
  | --- | --- | --- |
  | EX-AUTHORIZATION-005-03 | 組み込みの型でない型か、定義にない関係を指定した | 拒否理由を添えて許可しない |
  | EX-AUTHORIZATION-005-04 | 割当の保存先へ到達できない | エラーを返し、許可しない |
  | EX-AUTHORIZATION-005-05 | 関係の事実を組み立てないまま評価器へ届いた | 規則 `relationship_facts_present` により許可しない |

## Rule: REQ-AUTHORIZATION-006 他テナントの関係タプルは判定に寄与しない

### Example: EX-AUTHORIZATION-006-01 通常経路

- Given 別テナントに同じ接続先の識別子・関係・主体識別子の割当が登録されている
- When 呼び出し元が自テナントで CheckAccess を呼ぶ
- Then 別テナントの割当は読み出されず、判定は不許可になる

### Example: EX-AUTHORIZATION-006-02 本文が別テナントの識別子を含む

- Given 別テナントに同じ接続先の識別子・関係・主体識別子の割当が登録されている
- When 呼び出し元が自テナントで CheckAccess を呼ぶ
- But リクエスト本体が別テナントの識別子を含む
- Then 呼び出し元のテナントで解決した境界が優先され、対象テナントは変わらない

## Rule: REQ-AUTHORIZATION-009 判定の監査は非個人識別情報の要約だけを残す

### Example: EX-AUTHORIZATION-009-01 通常経路

- Given 判定に用いる割当が登録済みである
- When CheckAccess が判定を下す
- Then 監査イベントはリソース型、関係、許可・不許可、組み込みの定義のバージョン、関係名だけの経路、拒否理由、代行チェーンの段数を持つ
- Then リソース識別子はダイジェストとして残り、主体識別子と割当の内容は監査へ複製されない
