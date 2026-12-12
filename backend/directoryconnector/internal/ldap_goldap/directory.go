// Package ldap_goldap は、go-ldap で AD と OpenLDAP に TLS で接続し、bind してページングした検索を行う。
package ldap_goldap

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"

	directoryconnectordomain "github.com/ambi/idmagic/backend/directoryconnector/internal/domain"
	directoryconnectorports "github.com/ambi/idmagic/backend/directoryconnector/internal/ports"
)

type Config struct {
	URL      string
	StartTLS bool
	// TLS は証明書の検証に使う。RootCAs が nil なら OS の信頼する CA を使う。
	TLS          *tls.Config
	Dialect      directoryconnectordomain.Dialect
	BindDN       string
	BindPassword string
	PageSize     uint32
	Timeout      time.Duration
}

type Directory struct{ config Config }

// ErrPlaintextLDAP は、StartTLS を指定しない ldap:// の URL である (REQ-DIRECTORYCONNECTOR-002)。
var ErrPlaintextLDAP = errors.New("ldap: an ldap:// url requires start_tls")

// New は TLS を確立しない構成を拒否する。サーバーの名前を省いた TLS の構成には URL のホスト名を使う。
func New(config Config) (*Directory, error) {
	parsed, err := url.Parse(config.URL)
	if err != nil {
		return nil, fmt.Errorf("ldap url: %w", err)
	}
	switch parsed.Scheme {
	case "ldaps":
	case "ldap":
		if !config.StartTLS {
			return nil, ErrPlaintextLDAP
		}
	default:
		return nil, fmt.Errorf("ldap url: unsupported scheme %q", parsed.Scheme)
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if config.TLS != nil {
		tlsConfig = config.TLS.Clone()
	}
	if tlsConfig.ServerName == "" {
		tlsConfig.ServerName = parsed.Hostname()
	}
	config.TLS = tlsConfig
	return &Directory{config: config}, nil
}

// ValidateFilter は RFC 4515 のフィルターとして読めるかを確かめる。
func ValidateFilter(filter string) error {
	_, err := ldap.CompileFilter(filter)
	return err
}

// Connect は TLS を確立してから simple bind する。TLS の失敗では bind の要求を送らない。
func (d *Directory) Connect(ctx context.Context) (directoryconnectorports.DirectorySession, error) {
	return d.connect(ctx, d.config.BindDN, d.config.BindPassword)
}

func (d *Directory) connect(ctx context.Context, bindDN, password string) (*session, error) {
	options := []ldap.DialOpt{}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: d.config.Timeout}
	if deadline, ok := ctx.Deadline(); ok {
		dialer.Deadline = deadline
	}
	options = append(options, ldap.DialWithDialer(dialer))
	if !d.config.StartTLS {
		options = append(options, ldap.DialWithTLSConfig(d.config.TLS))
	}
	conn, err := ldap.DialURL(d.config.URL, options...)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}
	if d.config.Timeout > 0 {
		conn.SetTimeout(d.config.Timeout)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	session := &session{conn: conn, config: d.config, stop: stop}
	if d.config.StartTLS {
		if err := conn.StartTLS(d.config.TLS); err != nil {
			_ = session.Close()
			return nil, fmt.Errorf("start tls: %w", err)
		}
	}
	if err := conn.Bind(bindDN, password); err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("bind as %s: %w", bindDN, err)
	}
	return session, nil
}

type session struct {
	conn   *ldap.Conn
	config Config
	stop   func() bool
}

func (s *session) Close() error {
	s.stop()
	return s.conn.Close()
}

func (s *session) RootInfo(context.Context) (directoryconnectordomain.RootInfo, error) {
	if s.config.Dialect != directoryconnectordomain.ActiveDirectory {
		return directoryconnectordomain.RootInfo{}, nil
	}
	result, err := s.conn.Search(ldap.NewSearchRequest("", ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 0, false,
		"(objectClass=*)", []string{"highestCommittedUSN", "dsServiceName"}, nil))
	if err != nil {
		return directoryconnectordomain.RootInfo{}, fmt.Errorf("root dse: %w", err)
	}
	if len(result.Entries) != 1 {
		return directoryconnectordomain.RootInfo{}, errors.New("root dse: no entry")
	}
	root := result.Entries[0]
	usn, err := strconv.ParseInt(root.GetAttributeValue("highestCommittedUSN"), 10, 64)
	if err != nil {
		return directoryconnectordomain.RootInfo{}, fmt.Errorf("root dse highestCommittedUSN: %w", err)
	}
	server := root.GetAttributeValue("dsServiceName")
	if server == "" {
		return directoryconnectordomain.RootInfo{}, errors.New("root dse: no dsServiceName")
	}
	return directoryconnectordomain.RootInfo{Server: server, HighestUSN: usn}, nil
}

// completeRange は、AD が値の多い属性を `<名前>;range=<始め>-<終わり>` で一部だけ返したとき、終わりが
// `*` の範囲が返るまで続きを読み、すべての値を範囲の付かない名前で返す (REQ-DIRECTORYCONNECTOR-009)。
// 範囲の付かない属性はそのまま返す。
func (s *session) completeRange(ctx context.Context, dn, name string, values [][]byte) (string, [][]byte, error) {
	return completeRange(ctx, dn, name, values, func(request string) ([]*ldap.EntryAttribute, error) {
		result, err := s.conn.Search(ldap.NewSearchRequest(dn, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 0, false,
			"(objectClass=*)", []string{request}, nil))
		if err != nil || len(result.Entries) != 1 {
			return nil, err
		}
		return result.Entries[0].Attributes, nil
	})
}

// completeRange は、read で一つのエントリの `<名前>;range=<始め>-*` を読む手順で範囲の続きを読み足す。
// 範囲が進まない応答と、範囲の付いた値のない応答を失敗にする。
func completeRange(ctx context.Context, dn, name string, values [][]byte, read func(request string) ([]*ldap.EntryAttribute, error)) (string, [][]byte, error) {
	base, end, ranged := parseRange(name)
	if !ranged {
		return name, values, nil
	}
	all := slices.Clone(values)
	for end != "*" {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		last, err := strconv.Atoi(end)
		if err != nil {
			return "", nil, fmt.Errorf("ranged attribute %s of %s: %w", name, dn, err)
		}
		request := base + ";range=" + strconv.Itoa(last+1) + "-*"
		attributes, err := read(request)
		if err != nil {
			return "", nil, fmt.Errorf("read %s of %s: %w", request, dn, err)
		}
		next := ""
		for _, attribute := range attributes {
			if attributeBase, attributeEnd, ok := parseRange(attribute.Name); ok && strings.EqualFold(attributeBase, base) {
				next = attributeEnd
				all = append(all, attribute.ByteValues...)
			}
		}
		if following, err := strconv.Atoi(next); next == "" || (next != "*" && (err != nil || following <= last)) {
			return "", nil, fmt.Errorf("read %s of %s: the ranged values did not advance", request, dn)
		}
		end = next
	}
	return base, all, nil
}

// parseRange は `<名前>;range=<始め>-<終わり>` を名前と終わりに分ける。
func parseRange(name string) (base, end string, ok bool) {
	base, option, found := strings.Cut(name, ";range=")
	if !found {
		return "", "", false
	}
	_, end, found = strings.Cut(option, "-")
	return base, end, found && end != ""
}

// Search は RFC 2696 のページングで検索し、受け取ったページごとに page を呼ぶ。
func (s *session) Search(ctx context.Context, baseDN, filter string, attributes []string, page func([]directoryconnectordomain.Entry) error) error {
	paging := ldap.NewControlPaging(s.config.PageSize)
	request := ldap.NewSearchRequest(baseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 0, false,
		filter, attributes, []ldap.Control{paging})
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		result, err := s.conn.Search(request)
		if err != nil {
			return fmt.Errorf("search %s: %w", baseDN, err)
		}
		entries := make([]directoryconnectordomain.Entry, 0, len(result.Entries))
		for _, found := range result.Entries {
			entry := directoryconnectordomain.Entry{DN: found.DN}
			for _, attribute := range found.Attributes {
				name, values, err := s.completeRange(ctx, found.DN, attribute.Name, attribute.ByteValues)
				if err != nil {
					return err
				}
				entry.Attributes = append(entry.Attributes, directoryconnectordomain.Attribute{Name: name, Values: values})
			}
			entries = append(entries, entry)
		}
		if err := page(entries); err != nil {
			return err
		}
		returned, ok := ldap.FindControl(result.Controls, ldap.ControlTypePaging).(*ldap.ControlPaging)
		if !ok || len(returned.Cookie) == 0 {
			return nil
		}
		paging.SetCookie(returned.Cookie)
	}
}
