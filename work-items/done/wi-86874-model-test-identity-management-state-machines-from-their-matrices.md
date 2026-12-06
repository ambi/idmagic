---
status: completed
---

# IdManagement の User 以外の状態機械に、状態遷移表から予測するモデルベースのテストを加える

AgentLifecycle、DataExportLifecycle、DynamicMembershipEvaluationLifecycle に、状態遷移表から予測するモデルベースのテスト（全セルの網羅と、種を固定した乱数の操作列）を加えた。
`spec-diff` は規範の変更なしを示す。
予測と比較を `testing_statematrix` の `Cells`、`Predict`、`Compare` に移し、方法を `docs/development/testing.md` の「状態遷移表から予測するテスト」に書いた。
worker が起こす操作は worker の各段をテストから一段ずつ呼んで起こし、保持期限の経過は読み出すジョブの時刻をずらして起こす。
Agent の表は全セルで実装と一致した。
DataExport と再評価で見つけた五件の食い違い（`DataExportExpired`、`DynamicMembershipEvaluationStarted`、`DynamicMembershipEvaluationFailed` を発行しない、古い再評価のジョブの遷移の行、到達しないエクスポートの再試行のセル）は、現在の挙動のまま既知の項目として記録し、分類と解消を wi-73247 へ起票した。
表の故障三件と実装の故障三件を入れ、すべて検出することを確かめた。
