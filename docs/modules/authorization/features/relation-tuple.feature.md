# Feature: 関係タプルの例

## Rule: REQ-AUTHORIZATION-002 関係タプルの書き込みは組み込みの割当の形に適合するものだけを一括で適用する

### Example: EX-AUTHORIZATION-002-01 通常経路

- When 管理者が追加と削除を含む割当の差分を WriteMcpAssignments へ渡す
- Then 差分は 1 トランザクションで適用され、既に存在する組の再追加は冪等に扱われる
- Then レスポンスは書き込み後の整合トークンを返す

### Scenario Outline: 条件ごとの結果

- When 管理者が追加と削除を含む割当の差分を WriteMcpAssignments へ渡す
- But <condition>
- Then <result>

#### Examples:

  | example_id | condition | result |
  | --- | --- | --- |
  | EX-AUTHORIZATION-002-02 | 組み込みの型でない型か、定義にない関係を含む | RelationTupleInvalidError で拒否し、1 件も適用しない |
  | EX-AUTHORIZATION-002-05 | `scopes` が空の一覧である | RelationTupleInvalidError で拒否し、1 件も適用しない |
  | EX-AUTHORIZATION-002-04 | 同じ組が追加と削除の双方に現れる | RelationTupleInvalidError で拒否し、1 件も適用しない |

## Rule: REQ-AUTHORIZATION-020 接続先の利用割当の書き込み、一覧、確認は管理者に限られる

### Example: EX-AUTHORIZATION-020-01 管理者でない利用者の書き込み

- Given "alice" は認証済みだが `admin` ロールを持たない
- When "alice" が WriteMcpAssignments を呼ぶ
- Then AccessDeniedError で拒否される
- Then 割当は 1 件も書き込まれない

### Example: EX-AUTHORIZATION-020-02 管理者でない利用者の一覧と確認

- Given "alice" は認証済みだが `admin` ロールを持たない
- When "alice" が ListMcpAssignments または CheckMcpAssignment を呼ぶ
- Then AccessDeniedError で拒否され、応答は割当も判定も載せない
