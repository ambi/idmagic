package support_http

import (
	"net/url"

	"github.com/labstack/echo/v5"
)

// PathParam は、経路の引数を復号して返す。Echo は、要求のパスが符号化した "/" などを含むとき、符号化したまま照合して
// 引数を渡す。URL を client_id に持つクライアント (Client ID Metadata Document) の引数は、復号しないと保存値に一致しない。
func PathParam(c *echo.Context, name string) string {
	value := c.Param(name)
	if c.Request().URL.RawPath == "" {
		return value
	}
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return value
	}
	return decoded
}
