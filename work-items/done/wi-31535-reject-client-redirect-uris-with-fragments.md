---
status: completed
---

# フラグメントを含むリダイレクト URI の登録を拒否する

OAuth2 の動的登録と管理操作は、認可のリダイレクト URI にフラグメントがあれば、空のフラグメントも HTTP 400 の `invalid_client_metadata` で拒否する。
拒否時のクライアント、使用量、登録と更新のイベントを検証し、TypeSpec に登録エラーと URI の制約を反映した。
クエリとパーセント符号化を含む URI は指定値のまま保存し、旧実装で登録済みの URI は参照、部分更新、修正ができる。
`oidcc-redirect-uri-regfrag` の合格を確認して期待失敗の 2 件を削除し、削除後の Dynamic 計画も通過した。
