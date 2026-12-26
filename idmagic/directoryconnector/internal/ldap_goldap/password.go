package ldap_goldap

import (
	"context"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"

	directoryconnectordomain "github.com/ambi/idmagic/idmagic/directoryconnector/internal/domain"
	"github.com/ambi/idmagic/idmagic/shared/kernel"
	"github.com/go-ldap/ldap/v3"
)

var entryUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func identityFilter(dialect directoryconnectordomain.Dialect, externalID string) (string, bool) {
	if dialect == directoryconnectordomain.ActiveDirectory {
		return guidFilter("objectGUID", externalID)
	}
	if !entryUUIDPattern.MatchString(externalID) {
		return "", false
	}
	return "(entryUUID=" + ldap.EscapeFilter(externalID) + ")", true
}

func guidFilter(attribute, encoded string) (string, bool) {
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(raw) != 16 || base64.StdEncoding.EncodeToString(raw) != encoded {
		return "", false
	}
	var value strings.Builder
	for _, b := range raw {
		fmt.Fprintf(&value, `\%02x`, b)
	}
	return "(" + attribute + "=" + value.String() + ")", true
}

// VerifySourceAnchor は AD の設定済み sourceAnchor で一意に対象を検索し、objectGUID を照合する。
func (d *Directory) VerifySourceAnchor(ctx context.Context, scope directoryconnectordomain.Scope, externalID, anchor, attribute string) string {
	if d.config.Dialect != directoryconnectordomain.ActiveDirectory || !strings.EqualFold(attribute, "objectGUID") && !strings.EqualFold(attribute, "mS-DS-ConsistencyGuid") {
		return "invalid_credentials"
	}
	filter, ok := guidFilter(attribute, anchor)
	if !ok {
		return "invalid_credentials"
	}
	if _, ok := guidFilter("objectGUID", externalID); !ok {
		return "invalid_credentials"
	}
	service, err := d.connect(ctx, d.config.BindDN, d.config.BindPassword)
	if err != nil {
		return "directory_unavailable"
	}
	defer func() { _ = service.Close() }()
	var matches int
	for _, base := range scope.BaseDNs {
		result, err := service.conn.Search(ldap.NewSearchRequest(base, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 0, false, "(&"+scope.Filter+filter+")", []string{"objectGUID", attribute}, nil))
		if err != nil || len(result.Referrals) > 0 {
			return "directory_unavailable"
		}
		for _, entry := range result.Entries {
			matches++
			guid := entry.GetEqualFoldRawAttributeValues("objectGUID")
			anchors := entry.GetEqualFoldRawAttributeValues(attribute)
			if len(guid) != 1 || len(anchors) != 1 || base64.StdEncoding.EncodeToString(guid[0]) != externalID || base64.StdEncoding.EncodeToString(anchors[0]) != anchor {
				return "invalid_credentials"
			}
		}
	}
	if matches != 1 {
		return "invalid_credentials"
	}
	return "accepted"
}

// VerifyPassword はサービス接続と利用者の bind を分ける。再 bind で同期中の接続を変更しない。
func (d *Directory) VerifyPassword(ctx context.Context, scope directoryconnectordomain.Scope, externalID, password string) string {
	return d.verifyPassword(ctx, scope, externalID, password, "", "")
}

// VerifyIdentifierPassword は不変 ID で引いた同じエントリで、サインイン名も照合する。
func (d *Directory) VerifyIdentifierPassword(ctx context.Context, scope directoryconnectordomain.Scope, externalID, password, ldapAttribute, identifier string) string {
	if ldapAttribute == "" || kernel.NameKey(identifier) == "" {
		return "invalid_credentials"
	}
	return d.verifyPassword(ctx, scope, externalID, password, ldapAttribute, identifier)
}

func (d *Directory) verifyPassword(ctx context.Context, scope directoryconnectordomain.Scope, externalID, password, ldapAttribute, identifier string) string {
	filter, ok := identityFilter(d.config.Dialect, externalID)
	if !ok || password == "" {
		return "invalid_credentials"
	}
	service, err := d.connect(ctx, d.config.BindDN, d.config.BindPassword)
	if err != nil {
		return "directory_unavailable"
	}
	defer func() { _ = service.Close() }()
	var dns []string
	requested := []string{"1.1"}
	if ldapAttribute != "" {
		requested = []string{ldapAttribute}
	}
	for _, base := range scope.BaseDNs {
		result, err := service.conn.Search(ldap.NewSearchRequest(base, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 0, false, "(&"+scope.Filter+filter+")", requested, nil))
		if err != nil || len(result.Referrals) > 0 {
			return "directory_unavailable"
		}
		for _, entry := range result.Entries {
			if ldapAttribute != "" {
				var values []string
				for _, attribute := range entry.Attributes {
					if strings.EqualFold(attribute.Name, ldapAttribute) {
						values = append(values, attribute.Values...)
					}
				}
				if len(values) != 1 || kernel.NameKey(values[0]) != kernel.NameKey(identifier) {
					return "invalid_credentials"
				}
			}
			dns = append(dns, entry.DN)
		}
		if len(dns) > 1 {
			return "invalid_credentials"
		}
	}
	if len(dns) != 1 || dns[0] == "" {
		return "invalid_credentials"
	}
	user, err := d.connect(ctx, dns[0], password)
	if err == nil {
		_ = user.Close()
		return "accepted"
	}
	if ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials) {
		if d.config.Dialect == directoryconnectordomain.ActiveDirectory {
			return adPasswordRejection(err.Error())
		}
		return "invalid_credentials"
	}
	return "directory_unavailable"
}

// AD の診断値は利用者へ公開せず、管理者向けの分類にだけ使う。
var adBindData = regexp.MustCompile(`(?i)\bdata ([0-9a-f]+)(?:,|\s|$)`)

func adPasswordRejection(diagnostic string) string {
	match := adBindData.FindStringSubmatch(diagnostic)
	if len(match) != 2 {
		return "invalid_credentials"
	}
	switch strings.ToLower(match[1]) {
	case "775":
		return "account_locked"
	case "533":
		return "account_disabled"
	case "701":
		return "account_expired"
	case "532":
		return "password_expired"
	case "773":
		return "password_change_required"
	default:
		return "invalid_credentials"
	}
}
