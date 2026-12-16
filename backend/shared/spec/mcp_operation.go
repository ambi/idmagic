package spec

// ResourceTypeMcpOperation は接続先の割当の予約語彙である。
// 対象 ID は接続先の登録 ID とし、テナントのモデルでは上書きしない。
const ResourceTypeMcpOperation = "idmagic_mcp_operation"

// RelationMcpInvoke は、Gateway が評価でツールの実行を求めるときの関係である。資源 ID はツール名で、
// 割当の関係ではない。OAuth2 はツールの変更度から段階の関係を選んで割当を判定する (REQ-OAUTH2-083)。
const RelationMcpInvoke = "invoke"

// 割当の段階の関係 (REQ-AUTHORIZATION-016)。段階は累積で、use_read は use_reversible と use_all の
// 割当も、use_reversible は use_all の割当も根拠にする。一つの主体には接続先ごとに一つの段階を書く。
const (
	// RelationMcpUseRead は変更しないツールだけを使える段階である。
	RelationMcpUseRead = "use_read"
	// RelationMcpUseReversible は元に戻せる変更までのツールを使える段階である。
	RelationMcpUseReversible = "use_reversible"
	// RelationMcpUseAll は接続先のすべてのツールを使える段階である。
	RelationMcpUseAll = "use_all"
)

// McpStageRelations は段階の関係を狭い順に並べる。
var McpStageRelations = []string{RelationMcpUseRead, RelationMcpUseReversible, RelationMcpUseAll}
