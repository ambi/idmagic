---
status: completed
---

# テナントのロールを定義してから割り当てるようにし、未定義のロールの書き込みを拒否する

ロールを、テナントが先に定義してから割り当てる閉じた語彙にした。
`ListRoleDefinitions`、`CreateRoleDefinition`、`UpdateRoleDefinition`、`DeleteRoleDefinition` を足し（REQ-IDMANAGEMENT-112 から 115）、名前だけを返す `ListTenantRoleNames` を除いた。
組み込みの `admin` と `system_admin` は保存せず、変更も削除もできない。
名前は Entra のロールの値と同じ文字の規則で 120 文字まで、上限は組み込みを含めテナントあたり 1000 件、衝突は大文字と小文字を区別せずに判定する。
User と Group の書き込み、CSV、業務ロールの委任は、新しく加える定義のないロールを `invalid_role`（CSV は `invalid_roles`）で拒否し、対象がすでに持つ値は保つ（REQ-IDMANAGEMENT-116、093）。
割り当てが残る定義の削除は `role_definition_in_use` で拒否し、削除と割り当ての競合は受け入れた。
導入前の値はデータ移行で説明のない定義として取り込み、名前の規則と上限を当てない。
画面は定義だけを候補に示し、`admin` を新しく加える保存の前に確認を求める（REQ-IDMANAGEMENT-109）。
OAuth2 にあったロールの権限の画面は、IdManagement のロールの定義の画面に統合した。
