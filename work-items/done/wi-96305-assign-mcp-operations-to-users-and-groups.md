---
status: completed
---

# 管理コンソールで MCP の操作を利用者とグループへ割り当てる

組み込みの型 `idmagic_mcp_operation` の `invoke` と `invoke_any_target` が `group#member` を主体として受け付けるようにした（REQ-AUTHORIZATION-016 を変更）。
Group の成員は関係タプルを読まず、判定のたびに IdManagement の現在の所属（手動と、有効な規則の現在の版による動的グループ）で解決する。Agent は成員にならず、所属を解決できなければ評価不能として拒否する。
接続先の「利用割当」の画面に、操作ごとの利用者と Group の割当の一覧、追加、取消を加えた（REQ-AUTHORIZATION-019 を追加、画面の宣言 `McpResourceServerPages` を変更）。取消はその主体の操作の割当と対象の範囲をまとめて削除し、関係の一覧が打ち切られている間は取消を許さない。
接続の案内は Group への割当と利用割当の画面へのリンクを示す（REQ-OAUTH2-100 を変更）。REQ-OAUTH2-083 の文面は変えず、Group を経由した本人の割当で委任トークンの実行が通り、所属を外すと拒否されることを受け入れテストで確かめた。
判断：所属はタプルへ同期しない。動的グループの所属の変化はメンバーのイベントを発行しないためである。AccessControl は既存の `principals_idmanagement` のアダプターで `GroupRepository.ListGroupsByUser` を読み、モジュールの組は増やしていない。
脅威モデルに THREAT-122 を加えた。利用者、Agent、Group を削除した後の割当の後始末と、入れ子のグループ（wi-289）は対象外のままである。
