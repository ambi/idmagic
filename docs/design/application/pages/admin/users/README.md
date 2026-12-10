# ユーザー管理

この文書は、ユーザー管理のページ一覧を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[UI ページ](../../README.md) / [管理コンソール](../README.md)

## ページ一覧

| ページ | URL | 目的 |
| --- | --- | --- |
| [ロール一覧](../../../../../modules/identity-management/pages/admin-roles.md) | `/admin/roles` | テナントで割り当てられるロールを定義し、意味と付与人数を確認する |
| [ロール詳細](../../../../../modules/identity-management/pages/admin-role-detail.md) | `/admin/roles/$name` | 一つのロールの説明、権限と付与先を確認する |
| [ユーザーの CSV エクスポート](../../../../../modules/identity-management/pages/admin-user-export.md) | `/admin/users/exports` | 出力ジョブを開始し、完了した CSV を取得する |
| [ユーザー一覧](../../../../../modules/identity-management/pages/admin-users.md) | `/admin/users` | ユーザーを検索し、対象の確認と管理の入口を示す |
| [ユーザー詳細](../../../../../modules/identity-management/pages/admin-user-detail.md) | `/admin/users/$id` | 現在のプロフィール、権限、所属と認証の状態を確認する |
| [ユーザーの追加](../../../../../modules/identity-management/pages/admin-user-create.md) | `/admin/users/new` | 初期資格情報とプロフィールを指定してユーザーを作成する |
| [ユーザーの編集](../../../../../modules/identity-management/pages/admin-user-edit.md) | `/admin/users/$id/edit` | プロフィール、ロールとカスタム属性を一回の保存で変更する |
| [ユーザーの CSV インポート](../../../../../modules/identity-management/pages/admin-user-import.md) | `/admin/users/import` | CSV をプレビューしてから確認を経て適用し、行ごとの結果を確認する |
