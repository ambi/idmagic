package deps_http

import (
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
)

// AttributeValueResponse は User と Group の属性値の外部形である。user、group、管理の各
// HTTP アダプターが同じ形を返すため、ここで共有する。
type AttributeValueResponse struct {
	Type        idmdomain.AttributeType `json:"type"`
	String      *string                 `json:"string,omitempty"`
	Number      *float64                `json:"number,omitempty"`
	Boolean     *bool                   `json:"boolean,omitempty"`
	Date        *string                 `json:"date,omitempty"`
	StringArray []string                `json:"string_array,omitempty"`
}

// UserAttributeDefResponse は User の属性定義の外部形である。
type UserAttributeDefResponse struct {
	Key             string                             `json:"key"`
	Label           string                             `json:"label,omitempty"`
	Type            idmdomain.AttributeType            `json:"type"`
	MultiValued     bool                               `json:"multi_valued"`
	Required        bool                               `json:"required"`
	EditableByUser  bool                               `json:"editable_by_user"`
	WriteAuthority  userdomain.AttributeWriteAuthority `json:"write_authority,omitempty"`
	Unique          bool                               `json:"unique"`
	CaseInsensitive bool                               `json:"case_insensitive,omitempty"`
	ClaimName       *string                            `json:"claim_name,omitempty"`
	OIDCScope       *string                            `json:"oidc_scope,omitempty"`
	Visibility      idmdomain.AttrVisibility           `json:"visibility"`
	PII             bool                               `json:"pii"`
}

// ToAttributeValuesResponse は属性値のマップを写す。nil と空の区別を保つ。
func ToAttributeValuesResponse(values map[string]userdomain.AttributeValue) map[string]AttributeValueResponse {
	if values == nil {
		return nil
	}
	out := make(map[string]AttributeValueResponse, len(values))
	for key, v := range values {
		out[key] = AttributeValueResponse{
			Type: v.Type, String: v.String, Number: v.Number, Boolean: v.Boolean, Date: v.Date,
			StringArray: v.StringArray,
		}
	}
	return out
}

// ToUserAttributeDefsResponse は属性定義の列を写す。nil と空の区別を保つ。
func ToUserAttributeDefsResponse(defs []userdomain.UserAttributeDef) []UserAttributeDefResponse {
	if defs == nil {
		return nil
	}
	out := make([]UserAttributeDefResponse, len(defs))
	for i, d := range defs {
		out[i] = UserAttributeDefResponse{
			Key:             d.Key,
			Label:           d.Label,
			Type:            d.Type,
			MultiValued:     d.MultiValued,
			Required:        d.Required,
			EditableByUser:  d.EditableByUser,
			WriteAuthority:  d.WriteAuthority,
			Unique:          d.Unique,
			CaseInsensitive: d.CaseInsensitive,
			ClaimName:       d.ClaimName,
			OIDCScope:       d.OIDCScope,
			Visibility:      d.Visibility,
			PII:             d.PII,
		}
	}
	return out
}
