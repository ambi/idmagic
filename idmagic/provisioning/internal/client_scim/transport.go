package client_scim

import (
	"net/http"
	"net/url"
	"time"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"

	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
)

// newSafeHTTPClient builds an http.Client that re-resolves the target host and
// rejects non-public IPs at connect time (DNS-rebinding safe), honors the
// operator's forwarding proxy per REQ-SYSTEM-038, and re-validates each
// redirect target (idmagic/shared/security/tokens_jose.JWKResolver precedent,
// §配送・信頼性 SSRF/leak 対策). Production code must go through NewClient,
// which uses this; tests inject a plain http.Client (e.g.
// httptest.Server.Client()) instead.
func newSafeHTTPClient() *http.Client {
	return tracing.Client("scim_target", safehttp.NewClient(safehttp.Config{
		DialTimeout:    3 * time.Second,
		TLSTimeout:     3 * time.Second,
		RequestTimeout: 10 * time.Second,
		MaxRedirects:   3,
		ValidateURL: func(rawURL string) error {
			u, err := url.Parse(rawURL)
			if err != nil {
				return err
			}
			return provisioningdomain.ValidateOutboundBaseURL(u.Scheme + "://" + u.Host)
		},
	}))
}
