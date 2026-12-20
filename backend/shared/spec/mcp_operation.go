package spec

// ResourceTypeMcpOperation は接続先の割当の予約語彙である。
// 対象 ID は接続先の登録 ID とし、テナントのモデルでは上書きしない。
const ResourceTypeMcpOperation = "idmagic_mcp_operation"

// McpEntitlementsClaim はログイン連携型 Gateway に公開する段階のクレーム名である (REQ-OAUTH2-138)。
const McpEntitlementsClaim = "idmagic_mcp_entitlements"

// ResourceTypeMcpMethod は Gateway がツール以外の MCP の方法を評価させる組み込みの型である。
const ResourceTypeMcpMethod = "idmagic_mcp_method"

// RelationMcpInvoke は、Gateway が評価でツールの実行を求めるときの関係である。資源 ID はツール名で、
// 割当の関係ではない。OAuth2 はツールの変更度から段階の関係を選んで割当を判定する (REQ-OAUTH2-083)。
const RelationMcpInvoke = "invoke"

// 割当の段階の関係 (REQ-AUTHORIZATION-016)。段階は累積で、use_read は use_reversible と use_all の
// 割当も、use_reversible は use_all の割当も根拠にする。一つの主体には接続先ごとに一つの段階を書く。
const (
	// RelationMcpUseRead は変更しないツールだけを使える段階である。
	RelationMcpUseRead = "use_read"
	// RelationMcpUseReversible は取り消せる変更までのツールを使える段階である。
	RelationMcpUseReversible = "use_reversible"
	// RelationMcpUseAll は接続先のすべてのツールを使える段階である。
	RelationMcpUseAll = "use_all"
)

// McpStageRelations は段階の関係を狭い順に並べる。
var McpStageRelations = []string{RelationMcpUseRead, RelationMcpUseReversible, RelationMcpUseAll}

// 段階のスコープ (REQ-OAUTH2-124)。名前はすべての接続先に共通で、どの接続先のものかはトークンの aud が決める。
// 上位の段階のトークンは下位の段階のスコープも持つ。
const (
	// ScopeMcpRead は変更しないツールを呼べる段階のスコープである。
	ScopeMcpRead = "mcp.read"
	// ScopeMcpWrite は取り消せる変更までのツールを呼べる段階のスコープである。
	ScopeMcpWrite = "mcp.write"
	// ScopeMcpDestructive は取り消せない変更と変更度のないツールも呼べる段階のスコープである。
	ScopeMcpDestructive = "mcp.destructive"
)

// McpTierScopes は段階のスコープを狭い順に並べる。McpStageRelations と同じ順である。
var McpTierScopes = []string{ScopeMcpRead, ScopeMcpWrite, ScopeMcpDestructive}

// IsMcpTierScope は scope が段階のスコープかを返す。
func IsMcpTierScope(scope string) bool {
	return tierIndex(scope) >= 0
}

func tierIndex(scope string) int {
	for i, tier := range McpTierScopes {
		if tier == scope {
			return i
		}
	}
	return -1
}

// McpStageScopes は段階の関係の割当がトークンに載せる段階のスコープを、下位の段階を含めて返す。
// 段階の関係でなければ nil を返す。
func McpStageScopes(relation string) []string {
	for i, stage := range McpStageRelations {
		if stage == relation {
			return append([]string(nil), McpTierScopes[:i+1]...)
		}
	}
	return nil
}

// McpRequiredScope はツールの変更度が求める段階のスコープを返す。変更度がないか未知なら、管理者が確かめていない
// 変更を許さないよう、最も広い段階のスコープを返す (REQ-OAUTH2-083)。
func McpRequiredScope(impact string) string {
	switch impact {
	case "none":
		return ScopeMcpRead
	case "reversible":
		return ScopeMcpWrite
	default:
		return ScopeMcpDestructive
	}
}

// McpTierChanges は段階のスコープが許す最も強い変更度を返す。段階のスコープでなければ空を返す。同意の画面は、
// 登録を読まずにこの値を影響度として示す (REQ-OAUTH2-098)。
func McpTierChanges(scope string) string {
	switch scope {
	case ScopeMcpRead:
		return "none"
	case ScopeMcpWrite:
		return "reversible"
	case ScopeMcpDestructive:
		return "irreversible"
	}
	return ""
}

// McpStageRelationForImpact はツールの変更度について判定する割当の段階の関係を返す。
func McpStageRelationForImpact(impact string) string {
	return McpStageRelations[tierIndex(McpRequiredScope(impact))]
}

// McpScopeHolds は granted が段階のスコープ required を満たすかを返す。上位の段階のスコープは下位の段階を
// 満たす (MCP の認可の、広いスコープが狭いスコープを含む規則)。required が段階のスコープでなければ false を返す。
func McpScopeHolds(granted []string, required string) bool {
	need := tierIndex(required)
	if need < 0 {
		return false
	}
	for _, scope := range granted {
		if tierIndex(scope) >= need {
			return true
		}
	}
	return false
}
