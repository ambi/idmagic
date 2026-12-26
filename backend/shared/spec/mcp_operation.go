package spec

// ResourceTypeMcpOperation は接続先の割当の予約語彙である。
// 対象 ID は接続先の登録 ID とし、テナントのモデルでは上書きしない。
const ResourceTypeMcpOperation = "idmagic_mcp_operation"

// McpEntitlementsClaim はログイン連携型 Gateway に公開する、割当のスコープのクレーム名である (REQ-OAUTH2-138)。
const McpEntitlementsClaim = "idmagic_mcp_entitlements"

// RelationMcpInvoke は、Gateway が評価でツールの実行を求めるときの関係である。資源 ID はツール名で、
// 割当の関係ではない (REQ-OAUTH2-083)。
const RelationMcpInvoke = "invoke"

// RelationMcpUse は接続先の利用割当の関係である。何を許すかは割当のスコープが決める (REQ-AUTHORIZATION-016)。
const RelationMcpUse = "use"
