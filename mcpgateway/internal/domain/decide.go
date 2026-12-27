package domain

import "slices"

// UnmappedTool は規則のないツールの指標のラベルである。呼び出し元が決める名前を系列にしない。
const UnmappedTool = "unmapped"

const (
	// maxEvaluatedToolName は評価するツール名のコードポイント数の上限である。
	maxEvaluatedToolName = 128
	toolResourceType     = "idmagic_mcp_operation"
	toolRelation         = "invoke"
	methodResourceType   = "idmagic_mcp_method"
	methodRelation       = "access"
)

// preparationMethods はツールの呼び出しのほかに評価して転送する方法である (REQ-MCPGATEWAY-003)。
var preparationMethods = []string{"server/discover", "initialize", "notifications/initialized", "ping", "tools/list"}

// cancelledNotification は、従来のバージョンのクライアントが呼び出しを取り消す通知である (REQ-MCPGATEWAY-042)。
const cancelledNotification = "notifications/cancelled"

// Operation は評価へ渡す組である。
type Operation struct {
	ResourceType string
	Relation     string
	ResourceID   string
}

// EvaluationKind は要求の扱いである。
type EvaluationKind int

const (
	// EvaluateAndForward は評価が許可したときだけ転送する。
	EvaluateAndForward EvaluationKind = iota
	// DenyWithoutEvaluation は評価せず 403 で拒否する。
	DenyWithoutEvaluation
	// MethodNotFound は評価する操作のどれでもない方法である。
	MethodNotFound
)

// Evaluation は Decide の結果である。
type Evaluation struct {
	Kind      EvaluationKind
	Operation Operation
	// Reason は評価せずに拒否した理由である。
	Reason string
}

// Decide は解釈した要求から評価する操作を選ぶ (REQ-MCPGATEWAY-003)。ツールは組み込みの型の invoke、
// 準備の方法は idmagic_mcp_method の access で評価し、誰が使えるかは IdMagic の割当が決める。
func Decide(message Message) Evaluation {
	if message.Method != MethodToolsCall {
		if !slices.Contains(preparationMethods, message.Method) && (!message.Notification() || message.Method != cancelledNotification) {
			return Evaluation{Kind: MethodNotFound, Reason: "method_not_supported"}
		}
		return Evaluation{Kind: EvaluateAndForward, Operation: Operation{ResourceType: methodResourceType, Relation: methodRelation, ResourceID: message.Method}}
	}
	if len([]rune(message.ToolName)) > maxEvaluatedToolName {
		return Evaluation{Kind: DenyWithoutEvaluation, Reason: "tool_name_too_long"}
	}
	return Evaluation{Kind: EvaluateAndForward, Operation: Operation{ResourceType: toolResourceType, Relation: toolRelation, ResourceID: message.ToolName}}
}
