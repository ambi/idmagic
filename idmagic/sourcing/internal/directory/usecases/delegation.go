package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"uuid"

	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	directorydomain "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/domain"
	directoryinternalports "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/ports"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type Delegation struct {
	Service      *Service
	Correlations directoryinternalports.CorrelationRepository
	Challenges   directoryinternalports.PasswordChallengeStore
	Locks        directoryinternalports.IngestionRunRepository
	Users        userports.UserRepository
	ScimRefs     scimports.ScimRepository
	Now          func() time.Time
}

type PasswordVerification struct {
	Delegated bool
	Result    directorydomain.PasswordResult
}

// WithPasswordConfigurationLock は短い設定変更と資格情報の保存だけを直列化する。
// 配送の待機で使うとテナント全体のパスワード操作を停止させるため、Verify では保持しない。
func (d *Delegation) WithPasswordConfigurationLock(ctx context.Context, apply func() error) error {
	tenantID := tenantports.TenantID(ctx)
	return d.Locks.WithConnectorLock(ctx, tenantID, "password-configuration", apply)
}

func (d *Delegation) RegisterEncryption(ctx context.Context, connector directorydomain.Connector, jwk map[string]any) (string, error) {
	kid, err := tokens_jose.ValidateEncryptionJWK(jwk)
	if err != nil || kid == connector.KeyID {
		return "", ErrInvalidKey
	}
	err = d.WithPasswordConfigurationLock(ctx, func() error {
		return d.Service.update(ctx, connector.TenantID, connector.ID, func(c directorydomain.Connector, _ time.Time) (directorydomain.Connector, bool, error) {
			if c.Status != directorydomain.StatusActive || c.KeyID != connector.KeyID {
				return c, false, directoryinternalports.ErrDelegationUnavailable
			}
			if c.EncryptionKeyID == kid {
				return c, false, nil
			}
			c.EncryptionPublicKey = publicMembers(jwk)
			c.EncryptionKeyID = kid
			c.Revision++
			return c, true, nil
		})
	})
	return kid, err
}

func (d *Delegation) Configure(ctx context.Context, id string, enabled bool) (directorydomain.Connector, error) {
	tenantID := tenantports.TenantID(ctx)
	err := d.WithPasswordConfigurationLock(ctx, func() error {
		return d.Service.update(ctx, tenantID, id, func(c directorydomain.Connector, _ time.Time) (directorydomain.Connector, bool, error) {
			if enabled {
				if c.Status != directorydomain.StatusActive || c.EncryptionKeyID == "" || c.EncryptionPublicKey == nil {
					return c, false, directoryinternalports.ErrDelegationUnavailable
				}
				users, err := d.Correlations.List(ctx, tenantID, id)
				if err != nil {
					return c, false, err
				}
				for _, correlation := range users {
					u, err := d.Users.FindBySub(ctx, correlation.UserID)
					if err != nil {
						return c, false, err
					}
					if u != nil && u.PasswordHash != "" {
						return c, false, directoryinternalports.ErrDelegationUnavailable
					}
				}
			}
			c.DelegatedAuthentication = enabled
			c.Revision++
			return c, true, nil
		})
	})
	if err != nil {
		return directorydomain.Connector{}, err
	}
	return d.Service.Get(ctx, tenantID, id)
}

func (d *Delegation) Verify(ctx context.Context, userID, password string) (PasswordVerification, error) {
	tenantID := tenantports.TenantID(ctx)
	corr, ref, err := d.passwordCorrelation(ctx, tenantID, userID)
	if err != nil {
		return PasswordVerification{Delegated: true, Result: directorydomain.PasswordConnectorUnavailable}, err
	}
	if corr == nil {
		return PasswordVerification{}, nil
	}
	c, err := d.Service.Get(ctx, tenantID, corr.ConnectorID)
	if err != nil {
		return PasswordVerification{Delegated: true, Result: directorydomain.PasswordConnectorUnavailable}, err
	}
	if !c.DelegatedAuthentication {
		if ref != nil {
			return PasswordVerification{Delegated: true, Result: directorydomain.PasswordConnectorUnavailable}, nil
		}
		return PasswordVerification{}, nil
	}
	result, err := d.verifyCorrelation(ctx, c, corr.ExternalID, password, "", "", ref)
	return PasswordVerification{Delegated: true, Result: result}, err
}

func (d *Delegation) VerifyIdentifier(ctx context.Context, connectorID, userID, attributeKey, identifier, password string) (PasswordVerification, error) {
	tenantID := tenantports.TenantID(ctx)
	refused := PasswordVerification{Delegated: true, Result: directorydomain.PasswordInvalid}
	if connectorID == "" || attributeKey == "" || identifier == "" {
		return refused, nil
	}
	corr, ref, err := d.passwordCorrelation(ctx, tenantID, userID)
	if err != nil || corr == nil || corr.ConnectorID != connectorID {
		return refused, err
	}
	c, err := d.Service.Get(ctx, tenantID, connectorID)
	if err != nil || !c.DelegatedAuthentication {
		return refused, err
	}
	result, err := d.verifyCorrelation(ctx, c, corr.ExternalID, password, attributeKey, identifier, ref)
	return PasswordVerification{Delegated: true, Result: result}, err
}

func (d *Delegation) AllowsLocalPassword(ctx context.Context, userID string) (bool, error) {
	corr, ref, err := d.passwordCorrelation(ctx, tenantports.TenantID(ctx), userID)
	if err != nil {
		return false, err
	}
	if corr == nil {
		return true, nil
	}
	if ref != nil {
		return false, nil
	}
	c, err := d.Service.Get(ctx, corr.TenantID, corr.ConnectorID)
	return err == nil && !c.DelegatedAuthentication, err
}

func (d *Delegation) Test(ctx context.Context, connectorID, userID, password string) (directorydomain.PasswordResult, error) {
	corr, ref, err := d.passwordCorrelation(ctx, tenantports.TenantID(ctx), userID)
	if err != nil {
		return "", err
	}
	if corr == nil || corr.ConnectorID != connectorID {
		return "", ErrNotFound
	}
	c, err := d.Service.Get(ctx, corr.TenantID, connectorID)
	if err != nil {
		return "", err
	}
	return d.verifyCorrelation(ctx, c, corr.ExternalID, password, "", "", ref)
}

func (d *Delegation) verify(ctx context.Context, c directorydomain.Connector, externalID, password, attributeKey, identifier string) (directorydomain.PasswordResult, error) {
	if password == "" || len(password) > 16384 {
		return directorydomain.PasswordInvalid, nil
	}
	operation := "verify_password"
	if attributeKey != "" {
		operation = "verify_password_for_identifier"
	}
	return d.challenge(ctx, c, directorydomain.PasswordPayload{Operation: operation, ExternalID: externalID, Password: password, IdentifierAttribute: attributeKey, Identifier: identifier})
}

func (d *Delegation) challenge(ctx context.Context, c directorydomain.Connector, request directorydomain.PasswordPayload) (directorydomain.PasswordResult, error) {
	if c.Status != directorydomain.StatusActive || c.EncryptionPublicKey == nil || c.EncryptionKeyID == "" {
		return directorydomain.PasswordConnectorUnavailable, nil
	}
	now := d.Now().UTC().Truncate(time.Microsecond)
	challenge := directorydomain.PasswordChallenge{ID: uuid.NewV4().String(), TenantID: c.TenantID, ConnectorID: c.ID, KeyID: c.EncryptionKeyID, Revision: c.Revision, ExpiresAt: now.Add(directorydomain.PasswordChallengeLifetime)}
	request.ID, request.TenantID, request.ConnectorID, request.KeyID, request.ExpiresAt = challenge.ID, c.TenantID, c.ID, c.EncryptionKeyID, challenge.ExpiresAt
	payload, err := json.Marshal(request) //nolint:gosec // 直後に公開鍵で暗号化し、平文はログと保存先へ出さない。
	if err != nil {
		return "", err
	}
	challenge.EncryptedRequest, err = tokens_jose.EncryptCompact(c.EncryptionPublicKey, payload)
	if err != nil {
		return "", err
	}
	if err := d.Challenges.Sweep(ctx, now); err != nil {
		return directorydomain.PasswordConnectorUnavailable, err
	}
	if err := d.Challenges.Enqueue(ctx, challenge, now); err != nil {
		return directorydomain.PasswordConnectorUnavailable, err
	}
	completed := false
	defer func() {
		if completed {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = d.Challenges.Delete(cleanup, c.TenantID, challenge.ID)
	}()
	wait, cancel := context.WithTimeout(ctx, directorydomain.PasswordChallengeLifetime)
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-wait.Done():
			return directorydomain.PasswordConnectorUnavailable, nil
		case <-tick.C:
			item, err := d.Challenges.Find(wait, c.TenantID, challenge.ID)
			if err != nil {
				return directorydomain.PasswordConnectorUnavailable, err
			}
			if item == nil || !d.Now().Before(challenge.ExpiresAt) {
				return directorydomain.PasswordConnectorUnavailable, nil
			}
			if item.Result != "" {
				latest, err := d.Service.Get(wait, c.TenantID, c.ID)
				if err != nil {
					return directorydomain.PasswordConnectorUnavailable, err
				}
				if latest.Status != directorydomain.StatusActive || latest.Revision != c.Revision || latest.EncryptionKeyID != c.EncryptionKeyID {
					return directorydomain.PasswordConnectorUnavailable, nil
				}
				completed = true
				return item.Result, nil
			}
		}
	}
}

func (d *Delegation) Poll(ctx context.Context, c directorydomain.Connector) (*directorydomain.PasswordChallenge, error) {
	if c.Status != directorydomain.StatusActive || c.EncryptionKeyID == "" {
		return nil, directoryinternalports.ErrDelegationUnavailable
	}
	if err := d.Challenges.Sweep(ctx, d.Now()); err != nil {
		return nil, err
	}
	wait, cancel := context.WithTimeout(ctx, directorydomain.PasswordPollLifetime)
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		latest, err := d.Service.Get(wait, c.TenantID, c.ID)
		if err != nil {
			return nil, pollError(wait, err)
		}
		if latest.Status != directorydomain.StatusActive || latest.Revision != c.Revision {
			return nil, directoryinternalports.ErrDelegationUnavailable
		}
		item, err := d.Challenges.Claim(wait, c.TenantID, c.ID, c.Revision, d.Now())
		if err != nil {
			return nil, pollError(wait, err)
		}
		if item != nil {
			return item, nil
		}
		select {
		case <-wait.Done():
			return nil, nil //nolint:nilnil // 待機の期限切れは空の 204 で再接続させる。
		case <-tick.C:
		}
	}
}

func (d *Delegation) Complete(ctx context.Context, c directorydomain.Connector, id string, result directorydomain.PasswordResult) error {
	latest, err := d.Service.Get(ctx, c.TenantID, c.ID)
	if err != nil {
		return err
	}
	if latest.Status != directorydomain.StatusActive || latest.Revision != c.Revision {
		return directoryinternalports.ErrDelegationUnavailable
	}
	return d.Challenges.Complete(ctx, c.TenantID, c.ID, id, c.Revision, result, d.Now())
}

// pollError は、待機の終了で中断した照会を失敗にしない。待機の期限は照会の途中でも切れる。
func pollError(wait context.Context, err error) error {
	if wait.Err() != nil && errors.Is(err, wait.Err()) {
		return nil
	}
	return err
}
