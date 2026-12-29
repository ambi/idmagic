// Package protocol_kerberos はチケットの暗号と SPNEGO の処理を既存の Kerberos 実装に委ねる。
package protocol_kerberos

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"slices"
	"sync"
	"time"

	negotiatedomain "github.com/ambi/idmagic/idmagic/authentication/internal/negotiate/domain"
	negotiateports "github.com/ambi/idmagic/idmagic/authentication/internal/negotiate/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/otuschhoff/gokrb5/v9/gssapi"
	"github.com/otuschhoff/gokrb5/v9/iana/etypeid"
	"github.com/otuschhoff/gokrb5/v9/keytab"
	"github.com/otuschhoff/gokrb5/v9/service"
	"github.com/otuschhoff/gokrb5/v9/spnego"
	"github.com/otuschhoff/gokrb5/v9/types"
)

type Verifier struct{}

const maxClockSkew = 5 * time.Minute

// replayCache はプロセス内の再送拒否を要求の間で共有する。
// gokrb5 v9 は渡さなければ acceptor ごとに空のキャッシュを作り、要求をまたぐ再送を見つけられない。
var replayCache = sync.OnceValue(func() *service.Cache { return service.NewReplayCache(maxClockSkew) })

// acceptedEncryption は AES の暗号方式（RFC 3962、RFC 8009）だけを受け付ける。RC4-HMAC は RFC 8429 が非推奨とする。
func acceptedEncryption(etype int32) bool {
	switch etype {
	case etypeid.AES128_CTS_HMAC_SHA1_96, etypeid.AES256_CTS_HMAC_SHA1_96, etypeid.AES128_CTS_HMAC_SHA256_128, etypeid.AES256_CTS_HMAC_SHA384_192:
		return true
	}
	return false
}

func LoadCertificate(path string) (*x509.Certificate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("negotiate: TLS certificate is unavailable")
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("negotiate: TLS certificate must be PEM")
	}
	return x509.ParseCertificate(block.Bytes)
}

// CheckFiles は起動時に鍵と証明書の不備を検出する。要求時にも読み直すので、鍵の更新に再起動は要らない。
func CheckFiles(config negotiatedomain.Config) error {
	kt, err := keytab.Load(config.KeytabFile)
	if err != nil {
		return fmt.Errorf("negotiate: keytab is unavailable or invalid")
	}
	found, aes := false, false
	for _, p := range kt.Principals() {
		if p.Realm == config.Realm && (types.PrincipalName{NameString: p.Components}).PrincipalNameString() == config.ServicePrincipal {
			found = true
			aes = aes || slices.ContainsFunc(kt.ETypesForPrincipal(p), acceptedEncryption)
		}
	}
	if !found {
		return fmt.Errorf("negotiate: configured SPN and realm are missing from keytab")
	}
	if !aes {
		return fmt.Errorf("negotiate: keytab has no AES key for the configured SPN; RC4 and DES are not accepted")
	}
	cert, err := LoadCertificate(config.CertificateFile)
	if err != nil {
		return err
	}
	return cert.VerifyHostname(config.ServicePrincipal[len("HTTP/"):])
}

func (Verifier) Verify(ctx context.Context, config negotiatedomain.Config, token []byte, clientIP string) (negotiateports.Verified, error) {
	if err := ctx.Err(); err != nil {
		return negotiateports.Verified{}, err
	}
	if len(token) == 0 || len(token) > 64*1024 {
		return negotiateports.Verified{}, fmt.Errorf("negotiate: invalid token length")
	}
	kt, err := keytab.Load(config.KeytabFile)
	if err != nil {
		return negotiateports.Verified{}, fmt.Errorf("negotiate: keytab is unavailable")
	}
	certificate, err := LoadCertificate(config.CertificateFile)
	if err != nil {
		return negotiateports.Verified{}, err
	}
	bindings, err := gssapi.TLSServerEndPoint(tls.ConnectionState{PeerCertificates: []*x509.Certificate{certificate}})
	if err != nil {
		return negotiateports.Verified{}, err
	}
	var negotiation spnego.SPNEGOToken
	if err := negotiation.Unmarshal(token); err != nil || !negotiation.Init {
		return negotiateports.Verified{}, fmt.Errorf("negotiate: invalid SPNEGO initial token")
	}
	var mechanism spnego.KRB5Token
	if err := mechanism.Unmarshal(negotiation.NegTokenInit.MechTokenBytes); err != nil || !mechanism.IsAPReq() {
		return negotiateports.Verified{}, fmt.Errorf("negotiate: Kerberos AP_REQ is required")
	}
	request := &mechanism.APReq
	if request.Ticket.Realm != config.Realm || request.Ticket.SName.PrincipalNameString() != config.ServicePrincipal {
		return negotiateports.Verified{}, fmt.Errorf("negotiate: service principal mismatch")
	}
	// 復号の前に判定する。gokrb5 は RC4 の PAC の署名（HMAC-MD5、-138）を解析できず、理由の分からない失敗になるためである。
	if !acceptedEncryption(request.Ticket.EncPart.EType) || !acceptedEncryption(request.EncryptedAuthenticator.EType) {
		return negotiateports.Verified{}, fmt.Errorf("etype %d/%d: %w", request.Ticket.EncPart.EType, request.EncryptedAuthenticator.EType, negotiateports.ErrUnsupportedEncryption)
	}
	var address types.HostAddress
	if clientIP != "" {
		address, err = types.GetHostAddress(net.JoinHostPort(clientIP, "0"))
		if err != nil {
			return negotiateports.Verified{}, err
		}
	}
	// 別に解析した AP_REQ は、共有の再送キーを暗号化前の authenticator から作るために使う。
	// この Verify は再送キャッシュを操作しない。SPNEGO と CBT の受理は直後の acceptor が行う。
	valid, err := request.Verify(kt, maxClockSkew, address, nil)
	if err != nil || !valid {
		return negotiateports.Verified{}, fmt.Errorf("negotiate: AP_REQ validation failed")
	}
	now := clock.Now()
	if !request.Ticket.DecryptedEncPart.EndTime.After(now) || request.Authenticator.CRealm != config.Realm || len(request.Authenticator.CName.NameString) != 1 {
		return negotiateports.Verified{}, fmt.Errorf("negotiate: ticket is expired or client realm is not accepted")
	}
	acceptor := spnego.NewAcceptor(kt,
		service.ServicePrincipals(config.ServicePrincipal+"@"+config.Realm),
		service.ClientAddress(address), service.MaxClockSkew(maxClockSkew), service.ReplayCache(replayCache()),
		service.ExtendedProtection(service.ExtendedProtectionRequired), service.ChannelBindings(&bindings),
	)
	authenticated, _, status := acceptor.AcceptSecContext(&negotiation)
	if !authenticated || status.Code != gssapi.StatusComplete {
		return negotiateports.Verified{}, fmt.Errorf("negotiate: SPNEGO or channel binding validation failed")
	}
	var reply []byte
	if response := acceptor.ResponseToken(); response != nil {
		reply, err = response.Marshal()
		if err != nil {
			return negotiateports.Verified{}, err
		}
	}
	identity := negotiatedomain.Principal{Realm: request.Authenticator.CRealm, Name: request.Authenticator.CName.NameString[0]}
	var userSID string
	if config.DirectoryConnectorID != "" && config.UserID(identity) == "" {
		// PAC はサービス鍵で署名を検証し、チケットの利用者と照合してから読む。
		present, pac, err := request.Ticket.GetPACType(kt, nil)
		if err != nil {
			return negotiateports.Verified{}, err
		}
		if present {
			validation := pac.KerbValidationInfo
			userSID = fmt.Sprintf("%s-%d", validation.LogonDomainID.String(), validation.UserID)
		}
	}
	encoded, err := json.Marshal([]any{config.Realm, config.ServicePrincipal, identity.Name, request.Authenticator.CTime.Unix(), request.Authenticator.Cusec})
	if err != nil {
		return negotiateports.Verified{}, err
	}
	digest := sha256.Sum256(encoded)
	return negotiateports.Verified{Principal: identity, UserSID: userSID, ReplayID: hex.EncodeToString(digest[:]), Reply: reply}, nil
}
