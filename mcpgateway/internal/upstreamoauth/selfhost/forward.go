package selfhost

import "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth"

// セルフホスト型の Gateway が使う転送の契約。
type (
	Caller         = upstreamoauth.Caller
	ForwardRequest = upstreamoauth.ForwardRequest
	Module         = upstreamoauth.Module
)

var (
	ErrConnectionRequired          = upstreamoauth.ErrConnectionRequired
	ErrReauthorizationRequired     = upstreamoauth.ErrReauthorizationRequired
	ErrUpstreamCredentialsRejected = upstreamoauth.ErrUpstreamCredentialsRejected
	ErrAccessDenied                = upstreamoauth.ErrAccessDenied
	ErrUnavailable                 = upstreamoauth.ErrUnavailable
)
