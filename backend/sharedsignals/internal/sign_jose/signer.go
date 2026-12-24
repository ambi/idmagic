// Package sign_jose は送信する SET の署名を、SigningKeys の ssf_signing の鍵で行う。
//
// CAEP Interoperability Profile は RS256 を求める。ID トークンの RS256 の鍵を使うと、SET を
// ID トークンと取り違えさせられるので、専用の用途の鍵に分ける (REQ-SIGNINGKEYS-017)。
package sign_jose

import (
	"context"
	"time"

	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	ssports "github.com/ambi/idmagic/backend/sharedsignals/ports"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

type Signer struct {
	KeyStore signingports.KeyStore
}

var _ ssports.SecurityEventTokenSigner = (*Signer)(nil)

func (s *Signer) Sign(ctx context.Context, tenantID string, claims map[string]any) (string, error) {
	ctx = signingports.WithKeyUsage(tenantports.WithTenantID(ctx, tenantID), signingdomain.KeyUsageSsfSigning)
	key, err := s.KeyStore.GetActiveKey(ctx, time.Now().UTC())
	if err != nil {
		return "", err
	}
	return tokens_jose.SignRS256(key.PrivateKey, key.Kid, map[string]string{"typ": "secevent+jwt"}, claims)
}
