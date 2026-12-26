// Package testing_push は、手元で動かす受信側へ実際の配送器で SET を送るテストの足場である。
package testing_push

import (
	"net/http"

	"github.com/ambi/idmagic/idmagic/sharedsignals/internal/push_http"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
)

// NewPusher は、client で接続する配送器を返す。本番の配送器が持つ公開アドレスの検査は行わない。
func NewPusher(client *http.Client) ssports.SecurityEventPusher {
	return &push_http.HTTPSecurityEventPusher{Client: client}
}
