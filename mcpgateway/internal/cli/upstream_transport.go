package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"
)

const upstreamDialTimeout = 10 * time.Second

var errUpstreamAddress = errors.New("upstream resolves to an address that is neither public nor in private_networks")

// managedUpstreamTransport は、公開アドレスと運用者が許した範囲だけに接続する (REQ-MCPGATEWAY-033)。
// 確かめたアドレスへそのまま接続し、二度目の名前解決で別の宛先へ変わらないようにする。
func managedUpstreamTransport(networks []netip.Prefix) http.RoundTripper {
	dialer := &net.Dialer{Timeout: upstreamDialTimeout}
	return &http.Transport{
		ForceAttemptHTTP2: true, TLSHandshakeTimeout: upstreamDialTimeout, IdleConnTimeout: 90 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, fmt.Errorf("resolve upstream: %w", err)
			}
			if err := checkUpstreamAddresses(addresses, networks); err != nil {
				return nil, err
			}
			var failures []error
			for _, ip := range addresses {
				connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
				if err == nil {
					return connection, nil
				}
				failures = append(failures, err)
			}
			return nil, errors.Join(failures...)
		},
	}
}

// checkUpstreamAddresses は、すべてのアドレスが公開されているか、許した範囲にあることを確かめる。
func checkUpstreamAddresses(addresses []netip.Addr, networks []netip.Prefix) error {
	if len(addresses) == 0 {
		return errors.New("upstream has no addresses")
	}
	for _, address := range addresses {
		ip := address.Unmap().WithZone("")
		allowed := slices.ContainsFunc(networks, func(network netip.Prefix) bool { return network.Contains(ip) })
		if !allowed && !safehttp.IsPublicIP(net.IP(ip.AsSlice())) {
			return errUpstreamAddress
		}
	}
	return nil
}
