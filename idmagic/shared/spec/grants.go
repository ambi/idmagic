package spec

import "slices"

// grantClientTypes は、grant ごとに使えるクライアントの種類である。
var grantClientTypes = map[GrantType][]ClientType{
	GrantAuthorizationCode: {ClientPublic, ClientConfidential},
	GrantRefreshToken:      {ClientPublic, ClientConfidential},
	GrantClientCredentials: {ClientConfidential},
	GrantDeviceCode:        {ClientPublic, ClientConfidential},
	GrantCiba:              {ClientConfidential},
}

func GrantAllowsClientType(g GrantType, ct ClientType) bool {
	return slices.Contains(grantClientTypes[g], ct)
}
