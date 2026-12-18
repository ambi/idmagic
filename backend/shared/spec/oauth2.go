package spec

// OAuth2 モジュールの双子定義のうち、client / consent / 認可詳細タイプ定義
// （OAuth2Client / Consent / AuthorizationDetailType 系）は internal/oauth2/domain へ
// 移設済み。本ファイルには authorization request / code / refresh /
// PAR / device / token claimsと、それらが参照する実行時
// AuthorizationDetail（複数 context 予定の型から参照されるため shared に残置）が残る。

const (
	TokenVaultConnectionDetailType = "token_vault_connection"
	ApprovedOperationDetailType    = "idmagic_approved_operation"
)

// IsBuiltinAuthorizationDetailType は製品が意味を定める認可詳細の種類を判定する。
func IsBuiltinAuthorizationDetailType(name string) bool {
	return name == TokenVaultConnectionDetailType || name == ApprovedOperationDetailType
}

// AuthorizationDetail は RFC 9396 の authorization_details の一要素である。
type AuthorizationDetail struct {
	Type       string         `json:"type"`
	Locations  []string       `json:"locations,omitempty"`
	Actions    []string       `json:"actions,omitempty"`
	Datatypes  []string       `json:"datatypes,omitempty"`
	Identifier string         `json:"identifier,omitempty"`
	Privileges []string       `json:"privileges,omitempty"`
	Fields     map[string]any `json:"fields,omitempty"`
}
