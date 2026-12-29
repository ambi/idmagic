package safehttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
)

// ErrAddressNotAllowed は、宛先のアドレスに、公開アドレスでも許した範囲でもないものがあることを表す。
var ErrAddressNotAllowed = errors.New("host resolves to a non-public address")

// nonPublicPrefixes は、公開の到達先として扱わない範囲である。IPv4 を埋め込む IPv6 の範囲
// (64:ff9b::/96、64:ff9b:1::/48、2001::/23、2002::/16) は、どこへ届くかを変換する側が決めるので含める。
var nonPublicPrefixes = func() []netip.Prefix {
	values := []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
		"::/128", "::1/128", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32",
		"2002::/16", "fc00::/7", "fe80::/10", "fec0::/10", "ff00::/8",
	}
	prefixes := make([]netip.Prefix, len(values))
	for i, value := range values {
		prefixes[i] = netip.MustParsePrefix(value)
	}
	return prefixes
}()

// IsPublicAddress は、アドレスが公開の到達先かを返す (REQ-SYSTEM-042)。IPv4 射影は IPv4 として判定する。
func IsPublicAddress(address netip.Addr) bool {
	address = address.Unmap().WithZone("")
	return address.IsValid() && !within(nonPublicPrefixes, address)
}

func within(prefixes []netip.Prefix, address netip.Addr) bool {
	return slices.ContainsFunc(prefixes, func(prefix netip.Prefix) bool { return prefix.Contains(address) })
}

// Destinations は、接続してよい宛先を決める。ゼロ値は公開アドレスだけを許す。
type Destinations struct {
	// Allowed は、公開アドレスのほかに運用者が許した範囲である。利用者が指定した値を入れない。
	Allowed []netip.Prefix
	// Lookup は名前解決を差し替える。nil なら net.DefaultResolver を使う。
	Lookup func(ctx context.Context, host string) ([]netip.Addr, error)
}

// Resolve は host のアドレスを返す。許さないアドレスが一つでもあれば ErrAddressNotAllowed を返し、
// 許すアドレスと混ぜた応答で検査を抜けさせない。
func (d Destinations) Resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	addresses, err := d.lookup(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve host: %w", err)
	}
	if len(addresses) == 0 {
		return nil, ErrAddressNotAllowed
	}
	checked := make([]netip.Addr, len(addresses))
	for i, address := range addresses {
		checked[i] = address.Unmap().WithZone("")
		if !IsPublicAddress(address) && !within(d.Allowed, checked[i]) {
			return nil, ErrAddressNotAllowed
		}
	}
	return checked, nil
}

func (d Destinations) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if address, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{address}, nil
	}
	if d.Lookup != nil {
		return d.Lookup(ctx, host)
	}
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}
