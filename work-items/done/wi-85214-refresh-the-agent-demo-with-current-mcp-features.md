---
status: completed
---

# AI エージェントのデモを最近の MCP の機能に合わせて作り直し、比べて劣る体験を実機能で改善する

社内文書アシスタントのデモを、これまで、準備、Agent に見えるツール、実行と拒否、一回の操作の承認、緊急時、記録の七場面に作り直した。
デモの Agent は `tools/list` を送り、`tools/call` で URL の elicitation を宣言する。
承認の場面は、主体が Agent のトークンではゲートウェイが起票しない（REQ-OAUTH2-093）ため、拒否に付いた明細のまま所有者へ CIBA で依頼し、承認した削除が一度だけ転送され再送が拒否される経路（REQ-OAUTH2-065、REQ-MCPGATEWAY-013）で見せる。
承認の規則は変えていない。
画面の「Okta 風と Ping 風」の節は除き、比較は手引きの「参照した公式ドキュメント」へ出典と確認日付きで移した。

仕様には二つの要件を足した。
REQ-IDMANAGEMENT-107 は、Agent の詳細から、その Agent の `ResourceAccessEvaluated` に絞った監査の検索へのリンクを示す。
REQ-OAUTH2-102 は、セルフホスト型の登録結果と一覧の詳細に、接続 URL と、`proxy` のモードでだけ一覧の絞り込みと URL の elicitation が働くという対応条件を示す。
HTTP 契約は変えていない。

承認を経た CIBA のトークンは承認者を主体にするので、承認者にも操作割当が要る。
利用者への割当の画面がないため、承認の場面は設定済みの開始点でだけ試せる。
この不足は [[wi-96305-assign-mcp-operations-to-users-and-groups]]、判定の記録をツール名と接続先で検索する不足は [[wi-99828-search-access-decisions-by-tool-and-resource-server]] に分けた。
