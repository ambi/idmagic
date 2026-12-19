package domain

// maxDownstreamScopes は上流の宛先に登録できるスコープの数の上限である (REQ-OAUTH2-117)。
const maxDownstreamScopes = 32

// McpDownstream は、セルフホスト型の Gateway の上流が許可を伴う交換で得るトークンの宛先である。
// 上流を別の登録にせず、交換の可否と、発行するトークンの aud とスコープをここから導く (REQ-OAUTH2-079)。
type McpDownstream struct {
	Resource string   `json:"resource"`
	Scopes   []string `json:"scopes"`
}

// isScopeSeparator は RFC 6749 の scope-token に使えない文字を判定する。
func isScopeSeparator(r rune) bool {
	return r <= ' ' || r == '"' || r == '\\' || r > '~'
}
