package spec

import "strings"

// IsAccountScope は scope が account リソースサーバー (レルムの IdMagic API) の操作スコープかを返す。
// `account:read`、`account:mfa:write` のように、操作の粒度はすべて `account:` の下に置く。
func IsAccountScope(scope string) bool {
	return strings.HasPrefix(scope, "account:")
}

// ssfScopePrefix は、受信側が SSF のストリームを扱うスコープの接頭辞である。
const ssfScopePrefix = "ssf."

// IsSsfScope は scope が SSF のストリームの管理のスコープかを返す。
func IsSsfScope(scope string) bool { return strings.HasPrefix(scope, ssfScopePrefix) }

// NamesRealmAPI は、宛先を指定しない要求の audience をレルムの IdMagic API にするスコープかを返す
// (RFC9068-DEFAULT-AUDIENCE)。
func NamesRealmAPI(scope string) bool { return IsAccountScope(scope) || IsSsfScope(scope) }
