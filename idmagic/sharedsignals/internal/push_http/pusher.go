// Package push_http implements ports.SecurityEventPusher: SSF push-based
// delivery of a signed Security Event Token to an external receiver's
// admin-configured delivery_endpoint (RFC 8417 / SSF push-based delivery).
package push_http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"

	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
)

var errNonPublicDestination = errors.New("delivery_endpoint does not resolve to a public address")

// HTTPSecurityEventPusher POSTs the SET's compact serialization to the
// receiver's delivery_endpoint. 接続のたびに safehttp が解決先を検査し、検査したアドレスへだけ接続する
// (REQ-SHAREDSIGNALS-017)。接続の再利用は次の要求の解決先を検査しないので使わない。
// リダイレクトには従わない。
type HTTPSecurityEventPusher struct {
	// Client is exported so tests can inject httptest.Server.Client()
	// directly, bypassing the public-IP dial restriction against loopback
	// test servers (idmagic/provisioning/client_scim.Client.HTTPClient
	// precedent). NewHTTPSecurityEventPusher sets it to the SSRF-safe
	// client; production code should always go through that constructor.
	Client       *http.Client
	destinations safehttp.Destinations
}

// NewHTTPSecurityEventPusher builds the production pusher.
func NewHTTPSecurityEventPusher() *HTTPSecurityEventPusher {
	p := newPusher(safehttp.Destinations{})
	p.Client.Transport = tracing.Transport("security_event_receiver", p.Client.Transport)
	return p
}

func newPusher(destinations safehttp.Destinations) *HTTPSecurityEventPusher {
	transport := safehttp.NewTransport(safehttp.Config{
		DialTimeout: 3 * time.Second, TLSTimeout: 3 * time.Second, Destinations: destinations,
	})
	transport.DisableKeepAlives = true
	return &HTTPSecurityEventPusher{destinations: destinations, Client: &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

var _ ssports.SecurityEventPusher = (*HTTPSecurityEventPusher)(nil)

// CheckDestination は配送先の字句と解決先を検査する。登録時に使う。
func (p *HTTPSecurityEventPusher) CheckDestination(ctx context.Context, endpoint string) error {
	if err := ssdomain.ValidateDeliveryEndpoint(endpoint); err != nil {
		return err
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return ssdomain.ErrDeliveryEndpointNotAllowed
	}
	if _, err := p.destinations.Resolve(ctx, parsed.Hostname()); err != nil {
		reason := "delivery_endpoint could not be resolved"
		if errors.Is(err, safehttp.ErrAddressNotAllowed) {
			reason = errNonPublicDestination.Error()
		}
		return fmt.Errorf("%w: %s", ssdomain.ErrDeliveryEndpointNotAllowed, reason)
	}
	return nil
}

// Push POSTs compactSET to endpoint per RFC 8935 §2.1 (RFC8935-PUSH-REQUEST):
// Content-Type: application/secevent+jwt, Accept: application/json, body = the raw compact JWT.
// authorization, if non-empty, is sent as the Authorization header verbatim
// (SsfTransmitterConfig.DeliveryAuthorization, e.g. "Bearer <token>"). Any
// non-2xx response or transport failure is returned as an error; the caller
// (usecases.ProcessDueDeliveries) turns that into retry/backoff/dead-letter
// state. エラーは配送の last_error として管理者へ見えるので、内部のアドレスを含めない。
func (p *HTTPSecurityEventPusher) Push(ctx context.Context, endpoint, authorization, compactSET string) error {
	if err := validateDeliveryEndpoint(endpoint); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(compactSET))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/secevent+jwt")
	req.Header.Set("Accept", "application/json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return fmt.Errorf("push security event token: %w", sanitizeTransportError(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("push security event token: receiver returned status %d", resp.StatusCode)
	}
	return nil
}

func sanitizeTransportError(err error) error {
	if errors.Is(err, safehttp.ErrAddressNotAllowed) {
		return errNonPublicDestination
	}
	var timeout interface{ Timeout() bool }
	if errors.As(err, &timeout) && timeout.Timeout() {
		return errors.New("the receiver timed out")
	}
	return errors.New("the receiver could not be reached")
}

func validateDeliveryEndpoint(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return errors.New("delivery_endpoint: the URL is invalid")
	}
	if parsed.Scheme != "https" {
		return errors.New("delivery_endpoint: https is required")
	}
	if parsed.Hostname() == "" || parsed.User != nil {
		return errors.New("delivery_endpoint: invalid authority or userinfo")
	}
	return nil
}
