// Code generated from spec/main.tsp by mise run generate-contract; DO NOT EDIT.

package contract_http

import "github.com/labstack/echo/v5"

// ActivateIdentityProviderConnection は操作 ActivateIdentityProviderConnection が宣言した状態コードの応答だけを書く。
type ActivateIdentityProviderConnection struct{}

func (ActivateIdentityProviderConnection) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (ActivateIdentityProviderConnection) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ActivateIdentityProviderConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ActivateIdentityProviderConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ActivateIdentityProviderConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// AddGroupAgentMember は操作 AddGroupAgentMember が宣言した状態コードの応答だけを書く。
type AddGroupAgentMember struct{}

func (AddGroupAgentMember) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (AddGroupAgentMember) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (AddGroupAgentMember) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (AddGroupAgentMember) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (AddGroupAgentMember) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// AddGroupMember は操作 AddGroupMember が宣言した状態コードの応答だけを書く。
type AddGroupMember struct{}

func (AddGroupMember) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (AddGroupMember) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (AddGroupMember) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (AddGroupMember) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (AddGroupMember) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (AddGroupMember) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// ApplyAdminGroupImport は操作 ApplyAdminGroupImport が宣言した状態コードの応答だけを書く。
type ApplyAdminGroupImport struct{}

func (ApplyAdminGroupImport) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (ApplyAdminGroupImport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ApplyAdminGroupImport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ApplyAdminGroupImport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ApplyAdminGroupImport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// ApplyAdminGroupMemberImport は操作 ApplyAdminGroupMemberImport が宣言した状態コードの応答だけを書く。
type ApplyAdminGroupMemberImport struct{}

func (ApplyAdminGroupMemberImport) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (ApplyAdminGroupMemberImport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ApplyAdminGroupMemberImport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ApplyAdminGroupMemberImport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ApplyAdminGroupMemberImport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// ApplyAdminUserImport は操作 ApplyAdminUserImport が宣言した状態コードの応答だけを書く。
type ApplyAdminUserImport struct{}

func (ApplyAdminUserImport) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (ApplyAdminUserImport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ApplyAdminUserImport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ApplyAdminUserImport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ApplyAdminUserImport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// ApproveDirectoryIngestionRun は操作 ApproveDirectoryIngestionRun が宣言した状態コードの応答だけを書く。
type ApproveDirectoryIngestionRun struct{}

func (ApproveDirectoryIngestionRun) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ApproveDirectoryIngestionRun) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ApproveDirectoryIngestionRun) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ApproveDirectoryIngestionRun) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ApproveDirectoryIngestionRun) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// ApproveResourceAccess は操作 ApproveResourceAccess が宣言した状態コードの応答だけを書く。
type ApproveResourceAccess struct{}

func (ApproveResourceAccess) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ApproveResourceAccess) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ApproveResourceAccess) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ApproveResourceAccess) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ApproveResourceAccess) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

func (ApproveResourceAccess) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// AssignApplication は操作 AssignApplication が宣言した状態コードの応答だけを書く。
type AssignApplication struct{}

func (AssignApplication) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (AssignApplication) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (AssignApplication) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (AssignApplication) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (AssignApplication) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// AuthenticateWithNegotiate は操作 AuthenticateWithNegotiate が宣言した状態コードの応答だけを書く。
type AuthenticateWithNegotiate struct{}

func (AuthenticateWithNegotiate) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (AuthenticateWithNegotiate) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (AuthenticateWithNegotiate) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (AuthenticateWithNegotiate) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (AuthenticateWithNegotiate) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (AuthenticateWithNegotiate) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// Authorize は操作 Authorize が宣言した状態コードの応答だけを書く。
type Authorize struct{}

func (Authorize) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (Authorize) Status302(c *echo.Context, body Body) error {
	return body.writeWith(c, 302)
}

func (Authorize) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (Authorize) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (Authorize) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (Authorize) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (Authorize) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// AuthorizeMyUpstreamOAuthConnection は操作 AuthorizeMyUpstreamOAuthConnection が宣言した状態コードの応答だけを書く。
type AuthorizeMyUpstreamOAuthConnection struct{}

func (AuthorizeMyUpstreamOAuthConnection) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (AuthorizeMyUpstreamOAuthConnection) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (AuthorizeMyUpstreamOAuthConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (AuthorizeMyUpstreamOAuthConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (AuthorizeMyUpstreamOAuthConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// BackchannelAuthenticate は操作 BackchannelAuthenticate が宣言した状態コードの応答だけを書く。
type BackchannelAuthenticate struct{}

func (BackchannelAuthenticate) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (BackchannelAuthenticate) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (BackchannelAuthenticate) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (BackchannelAuthenticate) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// BindAgentCredential は操作 BindAgentCredential が宣言した状態コードの応答だけを書く。
type BindAgentCredential struct{}

func (BindAgentCredential) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (BindAgentCredential) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (BindAgentCredential) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (BindAgentCredential) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (BindAgentCredential) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (BindAgentCredential) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (BindAgentCredential) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CancelAdminAuditExport は操作 CancelAdminAuditExport が宣言した状態コードの応答だけを書く。
type CancelAdminAuditExport struct{}

func (CancelAdminAuditExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (CancelAdminAuditExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CancelAdminAuditExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CancelAdminAuditExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CancelAdminAuditExport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CancelAdminAuditExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (CancelAdminAuditExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// CancelGroupExport は操作 CancelGroupExport が宣言した状態コードの応答だけを書く。
type CancelGroupExport struct{}

func (CancelGroupExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (CancelGroupExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CancelGroupExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CancelGroupExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CancelGroupExport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CancelGroupExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (CancelGroupExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// CancelGroupMemberExport は操作 CancelGroupMemberExport が宣言した状態コードの応答だけを書く。
type CancelGroupMemberExport struct{}

func (CancelGroupMemberExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (CancelGroupMemberExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CancelGroupMemberExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CancelGroupMemberExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CancelGroupMemberExport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CancelGroupMemberExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (CancelGroupMemberExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// CancelJob は操作 CancelJob が宣言した状態コードの応答だけを書く。
type CancelJob struct{}

func (CancelJob) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (CancelJob) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CancelJob) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CancelJob) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CancelJob) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// CancelSystemAuditExport は操作 CancelSystemAuditExport が宣言した状態コードの応答だけを書く。
type CancelSystemAuditExport struct{}

func (CancelSystemAuditExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (CancelSystemAuditExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CancelSystemAuditExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CancelSystemAuditExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CancelSystemAuditExport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CancelSystemAuditExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (CancelSystemAuditExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// CancelSystemJob は操作 CancelSystemJob が宣言した状態コードの応答だけを書く。
type CancelSystemJob struct{}

func (CancelSystemJob) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (CancelSystemJob) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CancelSystemJob) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CancelSystemJob) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CancelSystemJob) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// CancelUserExport は操作 CancelUserExport が宣言した状態コードの応答だけを書く。
type CancelUserExport struct{}

func (CancelUserExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (CancelUserExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CancelUserExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CancelUserExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CancelUserExport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CancelUserExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (CancelUserExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// ChangePassword は操作 ChangePassword が宣言した状態コードの応答だけを書く。
type ChangePassword struct{}

func (ChangePassword) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (ChangePassword) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ChangePassword) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ChangePassword) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ChangePassword) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CheckMcpAssignment は操作 CheckMcpAssignment が宣言した状態コードの応答だけを書く。
type CheckMcpAssignment struct{}

func (CheckMcpAssignment) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (CheckMcpAssignment) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CheckMcpAssignment) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CheckMcpAssignment) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// CheckSessionIframe は操作 CheckSessionIframe が宣言した状態コードの応答だけを書く。
type CheckSessionIframe struct{}

func (CheckSessionIframe) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// ClearUserRequiredAction は操作 ClearUserRequiredAction が宣言した状態コードの応答だけを書く。
type ClearUserRequiredAction struct{}

func (ClearUserRequiredAction) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ClearUserRequiredAction) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ClearUserRequiredAction) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ClearUserRequiredAction) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ClearUserRequiredAction) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CompleteDirectoryIngestionRun は操作 CompleteDirectoryIngestionRun が宣言した状態コードの応答だけを書く。
type CompleteDirectoryIngestionRun struct{}

func (CompleteDirectoryIngestionRun) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (CompleteDirectoryIngestionRun) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CompleteDirectoryIngestionRun) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CompleteDirectoryIngestionRun) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CompleteDirectoryIngestionRun) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// CompleteDirectoryPasswordChallenge は操作 CompleteDirectoryPasswordChallenge が宣言した状態コードの応答だけを書く。
type CompleteDirectoryPasswordChallenge struct{}

func (CompleteDirectoryPasswordChallenge) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (CompleteDirectoryPasswordChallenge) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CompleteDirectoryPasswordChallenge) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CompleteDirectoryPasswordChallenge) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// CompleteFederatedLogin は操作 CompleteFederatedLogin が宣言した状態コードの応答だけを書く。
type CompleteFederatedLogin struct{}

func (CompleteFederatedLogin) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (CompleteFederatedLogin) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CompleteFederatedLogin) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CompleteFederatedLogin) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CompleteFederatedLogin) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CompleteSamlFederatedLogin は操作 CompleteSamlFederatedLogin が宣言した状態コードの応答だけを書く。
type CompleteSamlFederatedLogin struct{}

func (CompleteSamlFederatedLogin) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (CompleteSamlFederatedLogin) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CompleteSamlFederatedLogin) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CompleteSamlFederatedLogin) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CompleteSamlFederatedLogin) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CompleteStepUpAuthentication は操作 CompleteStepUpAuthentication が宣言した状態コードの応答だけを書く。
type CompleteStepUpAuthentication struct{}

func (CompleteStepUpAuthentication) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (CompleteStepUpAuthentication) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CompleteStepUpAuthentication) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CompleteStepUpAuthentication) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CompleteStepUpAuthentication) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// CompleteUpstreamOAuthConnection は操作 CompleteUpstreamOAuthConnection が宣言した状態コードの応答だけを書く。
type CompleteUpstreamOAuthConnection struct{}

func (CompleteUpstreamOAuthConnection) Status302(c *echo.Context, body Body) error {
	return body.writeWith(c, 302)
}

// ConfigureDirectoryDelegation は操作 ConfigureDirectoryDelegation が宣言した状態コードの応答だけを書く。
type ConfigureDirectoryDelegation struct{}

func (ConfigureDirectoryDelegation) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ConfigureDirectoryDelegation) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ConfigureDirectoryDelegation) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ConfigureDirectoryDelegation) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ConfigureDirectoryDelegation) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ConfigureDirectoryDelegation) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// ConfigureEntraFederation は操作 ConfigureEntraFederation が宣言した状態コードの応答だけを書く。
type ConfigureEntraFederation struct{}

func (ConfigureEntraFederation) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ConfigureEntraFederation) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (ConfigureEntraFederation) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ConfigureEntraFederation) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ConfigureEntraFederation) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ConfigureEntraFederation) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ConfigureEntraFederation) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// ConfirmAgentObservation は操作 ConfirmAgentObservation が宣言した状態コードの応答だけを書く。
type ConfirmAgentObservation struct{}

func (ConfirmAgentObservation) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ConfirmAgentObservation) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ConfirmAgentObservation) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ConfirmAgentObservation) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ConfirmAgentObservation) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ConfirmAgentObservation) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// ConfirmBrowserMfaEnrollment は操作 ConfirmBrowserMfaEnrollment が宣言した状態コードの応答だけを書く。
type ConfirmBrowserMfaEnrollment struct{}

func (ConfirmBrowserMfaEnrollment) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ConfirmBrowserMfaEnrollment) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ConfirmBrowserMfaEnrollment) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ConfirmBrowserMfaEnrollment) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ConfirmBrowserMfaEnrollment) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// ConfirmEmailChange は操作 ConfirmEmailChange が宣言した状態コードの応答だけを書く。
type ConfirmEmailChange struct{}

func (ConfirmEmailChange) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ConfirmEmailChange) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ConfirmEmailChange) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ConfirmEmailChange) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (ConfirmEmailChange) Status410(c *echo.Context, body Body) error {
	return body.writeWith(c, 410)
}

// ConfirmTotpEnrollment は操作 ConfirmTotpEnrollment が宣言した状態コードの応答だけを書く。
type ConfirmTotpEnrollment struct{}

func (ConfirmTotpEnrollment) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (ConfirmTotpEnrollment) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ConfirmTotpEnrollment) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ConfirmTotpEnrollment) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ConfirmTotpEnrollment) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// CreateAccessReviewPlan は操作 CreateAccessReviewPlan が宣言した状態コードの応答だけを書く。
type CreateAccessReviewPlan struct{}

func (CreateAccessReviewPlan) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateAccessReviewPlan) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateAccessReviewPlan) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateAccessReviewPlan) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// CreateAdminApplication は操作 CreateAdminApplication が宣言した状態コードの応答だけを書く。
type CreateAdminApplication struct{}

func (CreateAdminApplication) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateAdminApplication) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateAdminApplication) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateAdminApplication) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateAdminApplication) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateAdminApplication) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateAdminCrossAppAccessIssuePolicy は操作 CreateAdminCrossAppAccessIssuePolicy が宣言した状態コードの応答だけを書く。
type CreateAdminCrossAppAccessIssuePolicy struct{}

func (CreateAdminCrossAppAccessIssuePolicy) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateAdminCrossAppAccessIssuePolicy) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateAdminCrossAppAccessIssuePolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateAdminCrossAppAccessIssuePolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateAdminCrossAppAccessIssuePolicy) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// CreateAdminCrossAppAccessRedeemPolicy は操作 CreateAdminCrossAppAccessRedeemPolicy が宣言した状態コードの応答だけを書く。
type CreateAdminCrossAppAccessRedeemPolicy struct{}

func (CreateAdminCrossAppAccessRedeemPolicy) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateAdminCrossAppAccessRedeemPolicy) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateAdminCrossAppAccessRedeemPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateAdminCrossAppAccessRedeemPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateAdminCrossAppAccessRedeemPolicy) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// CreateAdminMcpGateway は操作 CreateAdminMcpGateway が宣言した状態コードの応答だけを書く。
type CreateAdminMcpGateway struct{}

func (CreateAdminMcpGateway) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateAdminMcpGateway) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateAdminMcpGateway) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateAdminMcpGateway) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateAdminMcpGateway) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (CreateAdminMcpGateway) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// CreateAdminMcpResourceServer は操作 CreateAdminMcpResourceServer が宣言した状態コードの応答だけを書く。
type CreateAdminMcpResourceServer struct{}

func (CreateAdminMcpResourceServer) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateAdminMcpResourceServer) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateAdminMcpResourceServer) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateAdminMcpResourceServer) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateAdminMcpResourceServer) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateAdminMcpResourceServer) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (CreateAdminMcpResourceServer) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// CreateAdminOAuth2Client は操作 CreateAdminOAuth2Client が宣言した状態コードの応答だけを書く。
type CreateAdminOAuth2Client struct{}

func (CreateAdminOAuth2Client) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateAdminOAuth2Client) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateAdminOAuth2Client) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateAdminOAuth2Client) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateAdminOAuth2Client) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateAdminOAuth2Client) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateAdminUser は操作 CreateAdminUser が宣言した状態コードの応答だけを書く。
type CreateAdminUser struct{}

func (CreateAdminUser) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateAdminUser) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateAdminUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateAdminUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateAdminUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateAdminUser) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateAgentWorkloadBinding は操作 CreateAgentWorkloadBinding が宣言した状態コードの応答だけを書く。
type CreateAgentWorkloadBinding struct{}

func (CreateAgentWorkloadBinding) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateAgentWorkloadBinding) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateAgentWorkloadBinding) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateAgentWorkloadBinding) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateAgentWorkloadBinding) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CreateAgentWorkloadBinding) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateAgentWorkloadBinding) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateApplicationCategory は操作 CreateApplicationCategory が宣言した状態コードの応答だけを書く。
type CreateApplicationCategory struct{}

func (CreateApplicationCategory) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateApplicationCategory) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateApplicationCategory) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateApplicationCategory) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateApplicationCategory) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateApplicationCategory) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateApplicationFromTemplate は操作 CreateApplicationFromTemplate が宣言した状態コードの応答だけを書く。
type CreateApplicationFromTemplate struct{}

func (CreateApplicationFromTemplate) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateApplicationFromTemplate) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateApplicationFromTemplate) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateApplicationFromTemplate) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateApplicationFromTemplate) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateApplicationFromTemplate) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateDirectoryConnector は操作 CreateDirectoryConnector が宣言した状態コードの応答だけを書く。
type CreateDirectoryConnector struct{}

func (CreateDirectoryConnector) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateDirectoryConnector) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateDirectoryConnector) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateDirectoryConnector) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// CreateGroup は操作 CreateGroup が宣言した状態コードの応答だけを書く。
type CreateGroup struct{}

func (CreateGroup) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateGroup) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateGroup) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateGroup) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateGroup) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateGroup) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateIdentityProviderConnection は操作 CreateIdentityProviderConnection が宣言した状態コードの応答だけを書く。
type CreateIdentityProviderConnection struct{}

func (CreateIdentityProviderConnection) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateIdentityProviderConnection) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateIdentityProviderConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateIdentityProviderConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateIdentityProviderConnection) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateIdentityProviderConnection) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateLifecycleWorkflow は操作 CreateLifecycleWorkflow が宣言した状態コードの応答だけを書く。
type CreateLifecycleWorkflow struct{}

func (CreateLifecycleWorkflow) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateLifecycleWorkflow) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateLifecycleWorkflow) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateLifecycleWorkflow) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateLifecycleWorkflow) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// CreateRoleDefinition は操作 CreateRoleDefinition が宣言した状態コードの応答だけを書く。
type CreateRoleDefinition struct{}

func (CreateRoleDefinition) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateRoleDefinition) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateRoleDefinition) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateRoleDefinition) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateRoleDefinition) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateRoleDefinition) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateSamlIdentityProviderProfile は操作 CreateSamlIdentityProviderProfile が宣言した状態コードの応答だけを書く。
type CreateSamlIdentityProviderProfile struct{}

func (CreateSamlIdentityProviderProfile) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateSamlIdentityProviderProfile) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateSamlIdentityProviderProfile) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateSamlIdentityProviderProfile) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateSamlIdentityProviderProfile) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateSamlIdentityProviderProfile) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (CreateSamlIdentityProviderProfile) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// CreateScimGroup は操作 CreateScimGroup が宣言した状態コードの応答だけを書く。
type CreateScimGroup struct{}

func (CreateScimGroup) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateScimGroup) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateScimGroup) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateScimGroup) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateScimGroup) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CreateScimGroup) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateScimGroup) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateScimUser は操作 CreateScimUser が宣言した状態コードの応答だけを書く。
type CreateScimUser struct{}

func (CreateScimUser) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateScimUser) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateScimUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateScimUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateScimUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (CreateScimUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateScimUser) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateSsfStreamConfiguration は操作 CreateSsfStreamConfiguration が宣言した状態コードの応答だけを書く。
type CreateSsfStreamConfiguration struct{}

func (CreateSsfStreamConfiguration) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateSsfStreamConfiguration) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateSsfStreamConfiguration) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateSsfStreamConfiguration) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateSsfStreamConfiguration) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateSsfStreamConfiguration) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// CreateTenant は操作 CreateTenant が宣言した状態コードの応答だけを書く。
type CreateTenant struct{}

func (CreateTenant) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateTenant) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateTenant) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateTenant) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateTenant) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (CreateTenant) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// CreateUpstreamOAuthConnector は操作 CreateUpstreamOAuthConnector が宣言した状態コードの応答だけを書く。
type CreateUpstreamOAuthConnector struct{}

func (CreateUpstreamOAuthConnector) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateUpstreamOAuthConnector) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateUpstreamOAuthConnector) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateUpstreamOAuthConnector) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (CreateUpstreamOAuthConnector) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// CreateWagProvider は操作 CreateWagProvider が宣言した状態コードの応答だけを書く。
type CreateWagProvider struct{}

func (CreateWagProvider) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (CreateWagProvider) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (CreateWagProvider) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (CreateWagProvider) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// DecideAccessReview は操作 DecideAccessReview が宣言した状態コードの応答だけを書く。
type DecideAccessReview struct{}

func (DecideAccessReview) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DecideAccessReview) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DecideAccessReview) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DecideAccessReview) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DecideAccessReview) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DecideMyApprovalRequest は操作 DecideMyApprovalRequest が宣言した状態コードの応答だけを書く。
type DecideMyApprovalRequest struct{}

func (DecideMyApprovalRequest) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DecideMyApprovalRequest) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DecideMyApprovalRequest) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DecideMyApprovalRequest) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// DeleteAccessReviewPlan は操作 DeleteAccessReviewPlan が宣言した状態コードの応答だけを書く。
type DeleteAccessReviewPlan struct{}

func (DeleteAccessReviewPlan) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAccessReviewPlan) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DeleteAccessReviewPlan) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAccessReviewPlan) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteAccessReviewPlan) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeleteAdminAgentGuardrailDefault は操作 DeleteAdminAgentGuardrailDefault が宣言した状態コードの応答だけを書く。
type DeleteAdminAgentGuardrailDefault struct{}

func (DeleteAdminAgentGuardrailDefault) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAdminAgentGuardrailDefault) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAdminAgentGuardrailDefault) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// DeleteAdminAgentGuardrailPolicy は操作 DeleteAdminAgentGuardrailPolicy が宣言した状態コードの応答だけを書く。
type DeleteAdminAgentGuardrailPolicy struct{}

func (DeleteAdminAgentGuardrailPolicy) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAdminAgentGuardrailPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAdminAgentGuardrailPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteAdminAgentGuardrailPolicy) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteAdminApplication は操作 DeleteAdminApplication が宣言した状態コードの応答だけを書く。
type DeleteAdminApplication struct{}

func (DeleteAdminApplication) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAdminApplication) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAdminApplication) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteAdminApplication) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DeleteAdminApplication) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (DeleteAdminApplication) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// DeleteAdminCrossAppAccessIssuePolicy は操作 DeleteAdminCrossAppAccessIssuePolicy が宣言した状態コードの応答だけを書く。
type DeleteAdminCrossAppAccessIssuePolicy struct{}

func (DeleteAdminCrossAppAccessIssuePolicy) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAdminCrossAppAccessIssuePolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAdminCrossAppAccessIssuePolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteAdminCrossAppAccessIssuePolicy) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteAdminCrossAppAccessRedeemPolicy は操作 DeleteAdminCrossAppAccessRedeemPolicy が宣言した状態コードの応答だけを書く。
type DeleteAdminCrossAppAccessRedeemPolicy struct{}

func (DeleteAdminCrossAppAccessRedeemPolicy) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAdminCrossAppAccessRedeemPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAdminCrossAppAccessRedeemPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteAdminCrossAppAccessRedeemPolicy) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteAdminMcpGateway は操作 DeleteAdminMcpGateway が宣言した状態コードの応答だけを書く。
type DeleteAdminMcpGateway struct{}

func (DeleteAdminMcpGateway) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAdminMcpGateway) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAdminMcpGateway) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// DeleteAdminMcpResourceServer は操作 DeleteAdminMcpResourceServer が宣言した状態コードの応答だけを書く。
type DeleteAdminMcpResourceServer struct{}

func (DeleteAdminMcpResourceServer) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAdminMcpResourceServer) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAdminMcpResourceServer) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteAdminMcpResourceServer) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeleteAdminOAuth2Client は操作 DeleteAdminOAuth2Client が宣言した状態コードの応答だけを書く。
type DeleteAdminOAuth2Client struct{}

func (DeleteAdminOAuth2Client) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAdminOAuth2Client) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAdminOAuth2Client) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteAdminOAuth2Client) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DeleteAdminOAuth2Client) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (DeleteAdminOAuth2Client) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// DeleteAdminUser は操作 DeleteAdminUser が宣言した状態コードの応答だけを書く。
type DeleteAdminUser struct{}

func (DeleteAdminUser) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAdminUser) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DeleteAdminUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAdminUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteAdminUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DeleteAdminUser) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

func (DeleteAdminUser) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// DeleteAgent は操作 DeleteAgent が宣言した状態コードの応答だけを書く。
type DeleteAgent struct{}

func (DeleteAgent) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAgent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAgent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteAgent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DeleteAgent) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeleteAgentWorkloadBinding は操作 DeleteAgentWorkloadBinding が宣言した状態コードの応答だけを書く。
type DeleteAgentWorkloadBinding struct{}

func (DeleteAgentWorkloadBinding) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteAgentWorkloadBinding) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteAgentWorkloadBinding) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteAgentWorkloadBinding) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteApplicationCategory は操作 DeleteApplicationCategory が宣言した状態コードの応答だけを書く。
type DeleteApplicationCategory struct{}

func (DeleteApplicationCategory) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteApplicationCategory) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteApplicationCategory) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteApplicationCategory) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteApplicationIcon は操作 DeleteApplicationIcon が宣言した状態コードの応答だけを書く。
type DeleteApplicationIcon struct{}

func (DeleteApplicationIcon) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DeleteApplicationIcon) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteApplicationIcon) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteApplicationIcon) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteGroup は操作 DeleteGroup が宣言した状態コードの応答だけを書く。
type DeleteGroup struct{}

func (DeleteGroup) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteGroup) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteGroup) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteGroup) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DeleteGroup) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// DeleteIdentityProviderConnection は操作 DeleteIdentityProviderConnection が宣言した状態コードの応答だけを書く。
type DeleteIdentityProviderConnection struct{}

func (DeleteIdentityProviderConnection) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteIdentityProviderConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteIdentityProviderConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteIdentityProviderConnection) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeleteLifecycleWorkflow は操作 DeleteLifecycleWorkflow が宣言した状態コードの応答だけを書く。
type DeleteLifecycleWorkflow struct{}

func (DeleteLifecycleWorkflow) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteLifecycleWorkflow) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DeleteLifecycleWorkflow) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteLifecycleWorkflow) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteLifecycleWorkflow) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeleteProvisioningConnection は操作 DeleteProvisioningConnection が宣言した状態コードの応答だけを書く。
type DeleteProvisioningConnection struct{}

func (DeleteProvisioningConnection) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteProvisioningConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteProvisioningConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteProvisioningConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteRoleDefinition は操作 DeleteRoleDefinition が宣言した状態コードの応答だけを書く。
type DeleteRoleDefinition struct{}

func (DeleteRoleDefinition) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteRoleDefinition) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteRoleDefinition) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteRoleDefinition) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DeleteRoleDefinition) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeleteSamlIdentityProviderProfile は操作 DeleteSamlIdentityProviderProfile が宣言した状態コードの応答だけを書く。
type DeleteSamlIdentityProviderProfile struct{}

func (DeleteSamlIdentityProviderProfile) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteSamlIdentityProviderProfile) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DeleteSamlIdentityProviderProfile) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteSamlIdentityProviderProfile) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteSamlIdentityProviderProfile) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeleteSamlServiceProvider は操作 DeleteSamlServiceProvider が宣言した状態コードの応答だけを書く。
type DeleteSamlServiceProvider struct{}

func (DeleteSamlServiceProvider) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteSamlServiceProvider) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DeleteSamlServiceProvider) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteSamlServiceProvider) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteSamlServiceProvider) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeleteScimGroup は操作 DeleteScimGroup が宣言した状態コードの応答だけを書く。
type DeleteScimGroup struct{}

func (DeleteScimGroup) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteScimGroup) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DeleteScimGroup) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteScimGroup) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteScimGroup) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DeleteScimGroup) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeleteScimUser は操作 DeleteScimUser が宣言した状態コードの応答だけを書く。
type DeleteScimUser struct{}

func (DeleteScimUser) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteScimUser) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DeleteScimUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteScimUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteScimUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DeleteScimUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeleteSsfStream は操作 DeleteSsfStream が宣言した状態コードの応答だけを書く。
type DeleteSsfStream struct{}

func (DeleteSsfStream) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteSsfStream) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteSsfStream) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteSsfStream) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteSsfStreamConfiguration は操作 DeleteSsfStreamConfiguration が宣言した状態コードの応答だけを書く。
type DeleteSsfStreamConfiguration struct{}

func (DeleteSsfStreamConfiguration) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteSsfStreamConfiguration) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteSsfStreamConfiguration) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteSsfStreamConfiguration) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteTenantBrandingAsset は操作 DeleteTenantBrandingAsset が宣言した状態コードの応答だけを書く。
type DeleteTenantBrandingAsset struct{}

func (DeleteTenantBrandingAsset) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DeleteTenantBrandingAsset) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DeleteTenantBrandingAsset) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteTenantBrandingAsset) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// DeleteUpstreamOAuthConnector は操作 DeleteUpstreamOAuthConnector が宣言した状態コードの応答だけを書く。
type DeleteUpstreamOAuthConnector struct{}

func (DeleteUpstreamOAuthConnector) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteUpstreamOAuthConnector) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteUpstreamOAuthConnector) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteUpstreamOAuthConnector) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteWorkloadTrustBundle は操作 DeleteWorkloadTrustBundle が宣言した状態コードの応答だけを書く。
type DeleteWorkloadTrustBundle struct{}

func (DeleteWorkloadTrustBundle) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteWorkloadTrustBundle) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteWorkloadTrustBundle) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteWorkloadTrustBundle) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DeleteWsFedRelyingParty は操作 DeleteWsFedRelyingParty が宣言した状態コードの応答だけを書く。
type DeleteWsFedRelyingParty struct{}

func (DeleteWsFedRelyingParty) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DeleteWsFedRelyingParty) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DeleteWsFedRelyingParty) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeleteWsFedRelyingParty) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DeleteWsFedRelyingParty) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DeliverAuthorizationResponse は操作 DeliverAuthorizationResponse が宣言した状態コードの応答だけを書く。
type DeliverAuthorizationResponse struct{}

func (DeliverAuthorizationResponse) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DeliverAuthorizationResponse) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

// DeviceAuthorization は操作 DeviceAuthorization が宣言した状態コードの応答だけを書く。
type DeviceAuthorization struct{}

func (DeviceAuthorization) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DeviceAuthorization) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DeviceAuthorization) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DeviceAuthorization) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// DisableAdminUser は操作 DisableAdminUser が宣言した状態コードの応答だけを書く。
type DisableAdminUser struct{}

func (DisableAdminUser) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DisableAdminUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableAdminUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableAdminUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DisableAdminUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (DisableAdminUser) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// DisableAgent は操作 DisableAgent が宣言した状態コードの応答だけを書く。
type DisableAgent struct{}

func (DisableAgent) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DisableAgent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableAgent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableAgent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DisableAgent) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DisableAgentWorkloadBinding は操作 DisableAgentWorkloadBinding が宣言した状態コードの応答だけを書く。
type DisableAgentWorkloadBinding struct{}

func (DisableAgentWorkloadBinding) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DisableAgentWorkloadBinding) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableAgentWorkloadBinding) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableAgentWorkloadBinding) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DisableDirectoryConnector は操作 DisableDirectoryConnector が宣言した状態コードの応答だけを書く。
type DisableDirectoryConnector struct{}

func (DisableDirectoryConnector) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DisableDirectoryConnector) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableDirectoryConnector) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableDirectoryConnector) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DisableDynamicGroupRule は操作 DisableDynamicGroupRule が宣言した状態コードの応答だけを書く。
type DisableDynamicGroupRule struct{}

func (DisableDynamicGroupRule) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DisableDynamicGroupRule) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableDynamicGroupRule) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableDynamicGroupRule) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// DisableIdentityProviderConnection は操作 DisableIdentityProviderConnection が宣言した状態コードの応答だけを書く。
type DisableIdentityProviderConnection struct{}

func (DisableIdentityProviderConnection) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DisableIdentityProviderConnection) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DisableIdentityProviderConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableIdentityProviderConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableIdentityProviderConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DisableLifecycleWorkflow は操作 DisableLifecycleWorkflow が宣言した状態コードの応答だけを書く。
type DisableLifecycleWorkflow struct{}

func (DisableLifecycleWorkflow) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DisableLifecycleWorkflow) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DisableLifecycleWorkflow) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableLifecycleWorkflow) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableLifecycleWorkflow) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DisableSsfStream は操作 DisableSsfStream が宣言した状態コードの応答だけを書く。
type DisableSsfStream struct{}

func (DisableSsfStream) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DisableSsfStream) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableSsfStream) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableSsfStream) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DisableTenant は操作 DisableTenant が宣言した状態コードの応答だけを書く。
type DisableTenant struct{}

func (DisableTenant) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DisableTenant) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DisableTenant) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableTenant) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableTenant) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DisableTenantDataKey は操作 DisableTenantDataKey が宣言した状態コードの応答だけを書く。
type DisableTenantDataKey struct{}

func (DisableTenantDataKey) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DisableTenantDataKey) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DisableTenantDataKey) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableTenantDataKey) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableTenantDataKey) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DisableTenantKey は操作 DisableTenantKey が宣言した状態コードの応答だけを書く。
type DisableTenantKey struct{}

func (DisableTenantKey) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DisableTenantKey) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DisableTenantKey) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableTenantKey) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableTenantKey) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DisableTenantKey) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// DisableWorkloadTrustBundle は操作 DisableWorkloadTrustBundle が宣言した状態コードの応答だけを書く。
type DisableWorkloadTrustBundle struct{}

func (DisableWorkloadTrustBundle) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (DisableWorkloadTrustBundle) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DisableWorkloadTrustBundle) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DisableWorkloadTrustBundle) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DiscardDirectoryIngestionRun は操作 DiscardDirectoryIngestionRun が宣言した状態コードの応答だけを書く。
type DiscardDirectoryIngestionRun struct{}

func (DiscardDirectoryIngestionRun) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DiscardDirectoryIngestionRun) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DiscardDirectoryIngestionRun) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DiscardDirectoryIngestionRun) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DiscardDirectoryIngestionRun) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// DiscoverAdminMcpGatewayUpstreamTools は操作 DiscoverAdminMcpGatewayUpstreamTools が宣言した状態コードの応答だけを書く。
type DiscoverAdminMcpGatewayUpstreamTools struct{}

func (DiscoverAdminMcpGatewayUpstreamTools) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DiscoverAdminMcpGatewayUpstreamTools) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DiscoverAdminMcpGatewayUpstreamTools) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DiscoverAdminMcpGatewayUpstreamTools) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DiscoverAdminMcpGatewayUpstreamTools) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DiscoverAdminMcpGatewayUpstreamTools) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

func (DiscoverAdminMcpGatewayUpstreamTools) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// DiscoverIdentityProviders は操作 DiscoverIdentityProviders が宣言した状態コードの応答だけを書く。
type DiscoverIdentityProviders struct{}

func (DiscoverIdentityProviders) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// DiscoverUpstreamOAuth は操作 DiscoverUpstreamOAuth が宣言した状態コードの応答だけを書く。
type DiscoverUpstreamOAuth struct{}

func (DiscoverUpstreamOAuth) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DiscoverUpstreamOAuth) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DiscoverUpstreamOAuth) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DiscoverUpstreamOAuth) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DiscoverUpstreamOAuth) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// DiscoverWorkloadIssuerMetadata は操作 DiscoverWorkloadIssuerMetadata が宣言した状態コードの応答だけを書く。
type DiscoverWorkloadIssuerMetadata struct{}

func (DiscoverWorkloadIssuerMetadata) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DiscoverWorkloadIssuerMetadata) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DiscoverWorkloadIssuerMetadata) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DiscoverWorkloadIssuerMetadata) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// DownloadAdminAuditExport は操作 DownloadAdminAuditExport が宣言した状態コードの応答だけを書く。
type DownloadAdminAuditExport struct{}

func (DownloadAdminAuditExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DownloadAdminAuditExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DownloadAdminAuditExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DownloadAdminAuditExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DownloadAdminAuditExport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (DownloadAdminAuditExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (DownloadAdminAuditExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// DownloadDefaultSamlSigningCertificate は操作 DownloadDefaultSamlSigningCertificate が宣言した状態コードの応答だけを書く。
type DownloadDefaultSamlSigningCertificate struct{}

func (DownloadDefaultSamlSigningCertificate) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DownloadDefaultSamlSigningCertificate) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DownloadGroupExportFile は操作 DownloadGroupExportFile が宣言した状態コードの応答だけを書く。
type DownloadGroupExportFile struct{}

func (DownloadGroupExportFile) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DownloadGroupExportFile) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DownloadGroupExportFile) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DownloadGroupExportFile) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DownloadGroupExportFile) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (DownloadGroupExportFile) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (DownloadGroupExportFile) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// DownloadGroupMemberExportFile は操作 DownloadGroupMemberExportFile が宣言した状態コードの応答だけを書く。
type DownloadGroupMemberExportFile struct{}

func (DownloadGroupMemberExportFile) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DownloadGroupMemberExportFile) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DownloadGroupMemberExportFile) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DownloadGroupMemberExportFile) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DownloadGroupMemberExportFile) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (DownloadGroupMemberExportFile) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (DownloadGroupMemberExportFile) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// DownloadSamlSigningCertificate は操作 DownloadSamlSigningCertificate が宣言した状態コードの応答だけを書く。
type DownloadSamlSigningCertificate struct{}

func (DownloadSamlSigningCertificate) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DownloadSamlSigningCertificate) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// DownloadSystemAuditExport は操作 DownloadSystemAuditExport が宣言した状態コードの応答だけを書く。
type DownloadSystemAuditExport struct{}

func (DownloadSystemAuditExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DownloadSystemAuditExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DownloadSystemAuditExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DownloadSystemAuditExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DownloadSystemAuditExport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (DownloadSystemAuditExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (DownloadSystemAuditExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// DownloadUserExportFile は操作 DownloadUserExportFile が宣言した状態コードの応答だけを書く。
type DownloadUserExportFile struct{}

func (DownloadUserExportFile) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DownloadUserExportFile) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DownloadUserExportFile) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (DownloadUserExportFile) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (DownloadUserExportFile) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (DownloadUserExportFile) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (DownloadUserExportFile) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// DryRunLifecycleWorkflow は操作 DryRunLifecycleWorkflow が宣言した状態コードの応答だけを書く。
type DryRunLifecycleWorkflow struct{}

func (DryRunLifecycleWorkflow) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (DryRunLifecycleWorkflow) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (DryRunLifecycleWorkflow) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (DryRunLifecycleWorkflow) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// EnableAdminUser は操作 EnableAdminUser が宣言した状態コードの応答だけを書く。
type EnableAdminUser struct{}

func (EnableAdminUser) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (EnableAdminUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (EnableAdminUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (EnableAdminUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (EnableAdminUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// EnableAgent は操作 EnableAgent が宣言した状態コードの応答だけを書く。
type EnableAgent struct{}

func (EnableAgent) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (EnableAgent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (EnableAgent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (EnableAgent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (EnableAgent) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// EnableAgentWorkloadBinding は操作 EnableAgentWorkloadBinding が宣言した状態コードの応答だけを書く。
type EnableAgentWorkloadBinding struct{}

func (EnableAgentWorkloadBinding) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (EnableAgentWorkloadBinding) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (EnableAgentWorkloadBinding) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (EnableAgentWorkloadBinding) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// EnableDynamicGroupRule は操作 EnableDynamicGroupRule が宣言した状態コードの応答だけを書く。
type EnableDynamicGroupRule struct{}

func (EnableDynamicGroupRule) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (EnableDynamicGroupRule) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (EnableDynamicGroupRule) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (EnableDynamicGroupRule) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// EnableLifecycleWorkflow は操作 EnableLifecycleWorkflow が宣言した状態コードの応答だけを書く。
type EnableLifecycleWorkflow struct{}

func (EnableLifecycleWorkflow) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (EnableLifecycleWorkflow) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (EnableLifecycleWorkflow) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (EnableLifecycleWorkflow) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (EnableLifecycleWorkflow) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// EnableSsfStream は操作 EnableSsfStream が宣言した状態コードの応答だけを書く。
type EnableSsfStream struct{}

func (EnableSsfStream) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (EnableSsfStream) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (EnableSsfStream) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (EnableSsfStream) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// EnableTenant は操作 EnableTenant が宣言した状態コードの応答だけを書く。
type EnableTenant struct{}

func (EnableTenant) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (EnableTenant) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (EnableTenant) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (EnableTenant) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (EnableTenant) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// EnableWorkloadTrustBundle は操作 EnableWorkloadTrustBundle が宣言した状態コードの応答だけを書く。
type EnableWorkloadTrustBundle struct{}

func (EnableWorkloadTrustBundle) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (EnableWorkloadTrustBundle) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (EnableWorkloadTrustBundle) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (EnableWorkloadTrustBundle) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// EndSession は操作 EndSession が宣言した状態コードの応答だけを書く。
type EndSession struct{}

func (EndSession) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (EndSession) Status302(c *echo.Context, body Body) error {
	return body.writeWith(c, 302)
}

func (EndSession) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (EndSession) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

// EnrollDirectoryConnector は操作 EnrollDirectoryConnector が宣言した状態コードの応答だけを書く。
type EnrollDirectoryConnector struct{}

func (EnrollDirectoryConnector) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (EnrollDirectoryConnector) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (EnrollDirectoryConnector) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

// EntraWsFederationSignIn は操作 EntraWsFederationSignIn が宣言した状態コードの応答だけを書く。
type EntraWsFederationSignIn struct{}

func (EntraWsFederationSignIn) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (EntraWsFederationSignIn) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (EntraWsFederationSignIn) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (EntraWsFederationSignIn) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (EntraWsFederationSignIn) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (EntraWsFederationSignIn) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (EntraWsFederationSignIn) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// EntraWsTrustIssue は操作 EntraWsTrustIssue が宣言した状態コードの応答だけを書く。
type EntraWsTrustIssue struct{}

func (EntraWsTrustIssue) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (EntraWsTrustIssue) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (EntraWsTrustIssue) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (EntraWsTrustIssue) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// EntraWsTrustMetadataExchange は操作 EntraWsTrustMetadataExchange が宣言した状態コードの応答だけを書く。
type EntraWsTrustMetadataExchange struct{}

func (EntraWsTrustMetadataExchange) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (EntraWsTrustMetadataExchange) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ExcludeAgentObservation は操作 ExcludeAgentObservation が宣言した状態コードの応答だけを書く。
type ExcludeAgentObservation struct{}

func (ExcludeAgentObservation) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ExcludeAgentObservation) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ExcludeAgentObservation) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ExcludeAgentObservation) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ExcludeAgentObservation) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// ExportAccountData は操作 ExportAccountData が宣言した状態コードの応答だけを書く。
type ExportAccountData struct{}

func (ExportAccountData) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ExportAccountData) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ExportAccountData) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ExportAccountData) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ExportAdminAuditEvents は操作 ExportAdminAuditEvents が宣言した状態コードの応答だけを書く。
type ExportAdminAuditEvents struct{}

func (ExportAdminAuditEvents) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ExportAdminAuditEvents) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ExportAdminAuditEvents) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ExportAdminAuditEvents) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ExportAdminAuditEvents) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (ExportAdminAuditEvents) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

func (ExportAdminAuditEvents) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

// ExportSystemAuditEvents は操作 ExportSystemAuditEvents が宣言した状態コードの応答だけを書く。
type ExportSystemAuditEvents struct{}

func (ExportSystemAuditEvents) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ExportSystemAuditEvents) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ExportSystemAuditEvents) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ExportSystemAuditEvents) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ExportSystemAuditEvents) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (ExportSystemAuditEvents) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

func (ExportSystemAuditEvents) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

// FinishWebAuthnRegistration は操作 FinishWebAuthnRegistration が宣言した状態コードの応答だけを書く。
type FinishWebAuthnRegistration struct{}

func (FinishWebAuthnRegistration) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (FinishWebAuthnRegistration) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (FinishWebAuthnRegistration) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (FinishWebAuthnRegistration) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (FinishWebAuthnRegistration) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// GenerateRecoveryCodes は操作 GenerateRecoveryCodes が宣言した状態コードの応答だけを書く。
type GenerateRecoveryCodes struct{}

func (GenerateRecoveryCodes) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GenerateRecoveryCodes) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GenerateRecoveryCodes) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GenerateRecoveryCodes) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// GetAccountContext は操作 GetAccountContext が宣言した状態コードの応答だけを書く。
type GetAccountContext struct{}

func (GetAccountContext) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAccountContext) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAccountContext) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetAccountSecurity は操作 GetAccountSecurity が宣言した状態コードの応答だけを書く。
type GetAccountSecurity struct{}

func (GetAccountSecurity) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAccountSecurity) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAccountSecurity) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAccountSecurity) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAccountSummary は操作 GetAccountSummary が宣言した状態コードの応答だけを書く。
type GetAccountSummary struct{}

func (GetAccountSummary) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAccountSummary) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAccountSummary) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAccountSummary) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminAgentGuardrailDefault は操作 GetAdminAgentGuardrailDefault が宣言した状態コードの応答だけを書く。
type GetAdminAgentGuardrailDefault struct{}

func (GetAdminAgentGuardrailDefault) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminAgentGuardrailDefault) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminAgentGuardrailDefault) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetAdminAgentGuardrailPolicy は操作 GetAdminAgentGuardrailPolicy が宣言した状態コードの応答だけを書く。
type GetAdminAgentGuardrailPolicy struct{}

func (GetAdminAgentGuardrailPolicy) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminAgentGuardrailPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminAgentGuardrailPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminAgentGuardrailPolicy) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminAgentSignInPolicy は操作 GetAdminAgentSignInPolicy が宣言した状態コードの応答だけを書く。
type GetAdminAgentSignInPolicy struct{}

func (GetAdminAgentSignInPolicy) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminAgentSignInPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminAgentSignInPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminAgentSignInPolicy) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminApplication は操作 GetAdminApplication が宣言した状態コードの応答だけを書く。
type GetAdminApplication struct{}

func (GetAdminApplication) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminApplication) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminApplication) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminApplication) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminAuditEvent は操作 GetAdminAuditEvent が宣言した状態コードの応答だけを書く。
type GetAdminAuditEvent struct{}

func (GetAdminAuditEvent) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminAuditEvent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminAuditEvent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminAuditEvent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (GetAdminAuditEvent) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

// GetAdminAuditEventSearchOptions は操作 GetAdminAuditEventSearchOptions が宣言した状態コードの応答だけを書く。
type GetAdminAuditEventSearchOptions struct{}

func (GetAdminAuditEventSearchOptions) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminAuditEventSearchOptions) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminAuditEventSearchOptions) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetAdminAuditExport は操作 GetAdminAuditExport が宣言した状態コードの応答だけを書く。
type GetAdminAuditExport struct{}

func (GetAdminAuditExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminAuditExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminAuditExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminAuditExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (GetAdminAuditExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (GetAdminAuditExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// GetAdminConsent は操作 GetAdminConsent が宣言した状態コードの応答だけを書く。
type GetAdminConsent struct{}

func (GetAdminConsent) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminConsent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminConsent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminConsent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminGroupImport は操作 GetAdminGroupImport が宣言した状態コードの応答だけを書く。
type GetAdminGroupImport struct{}

func (GetAdminGroupImport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminGroupImport) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (GetAdminGroupImport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminGroupImport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminGroupImport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminGroupMemberImport は操作 GetAdminGroupMemberImport が宣言した状態コードの応答だけを書く。
type GetAdminGroupMemberImport struct{}

func (GetAdminGroupMemberImport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminGroupMemberImport) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (GetAdminGroupMemberImport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminGroupMemberImport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminGroupMemberImport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminIntegrationEndpoints は操作 GetAdminIntegrationEndpoints が宣言した状態コードの応答だけを書く。
type GetAdminIntegrationEndpoints struct{}

func (GetAdminIntegrationEndpoints) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminIntegrationEndpoints) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminIntegrationEndpoints) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminIntegrationEndpoints) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// GetAdminKey は操作 GetAdminKey が宣言した状態コードの応答だけを書く。
type GetAdminKey struct{}

func (GetAdminKey) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminKey) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (GetAdminKey) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminKey) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminKey) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminMcpGateway は操作 GetAdminMcpGateway が宣言した状態コードの応答だけを書く。
type GetAdminMcpGateway struct{}

func (GetAdminMcpGateway) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminMcpGateway) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminMcpGateway) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminMcpGateway) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (GetAdminMcpGateway) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// GetAdminMcpResourceServer は操作 GetAdminMcpResourceServer が宣言した状態コードの応答だけを書く。
type GetAdminMcpResourceServer struct{}

func (GetAdminMcpResourceServer) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminMcpResourceServer) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminMcpResourceServer) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminMcpResourceServer) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminOAuth2Client は操作 GetAdminOAuth2Client が宣言した状態コードの応答だけを書く。
type GetAdminOAuth2Client struct{}

func (GetAdminOAuth2Client) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminOAuth2Client) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminOAuth2Client) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminOAuth2Client) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminSettings は操作 GetAdminSettings が宣言した状態コードの応答だけを書く。
type GetAdminSettings struct{}

func (GetAdminSettings) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminSettings) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminSettings) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminSettings) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminUser は操作 GetAdminUser が宣言した状態コードの応答だけを書く。
type GetAdminUser struct{}

func (GetAdminUser) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAdminUserImport は操作 GetAdminUserImport が宣言した状態コードの応答だけを書く。
type GetAdminUserImport struct{}

func (GetAdminUserImport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAdminUserImport) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (GetAdminUserImport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAdminUserImport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAdminUserImport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAgent は操作 GetAgent が宣言した状態コードの応答だけを書く。
type GetAgent struct{}

func (GetAgent) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAgent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAgent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAgent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAgentAccessSummary は操作 GetAgentAccessSummary が宣言した状態コードの応答だけを書く。
type GetAgentAccessSummary struct{}

func (GetAgentAccessSummary) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAgentAccessSummary) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAgentAccessSummary) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAgentAccessSummary) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetApplicationIcon は操作 GetApplicationIcon が宣言した状態コードの応答だけを書く。
type GetApplicationIcon struct{}

func (GetApplicationIcon) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetApplicationIcon) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetAppSignInPolicy は操作 GetAppSignInPolicy が宣言した状態コードの応答だけを書く。
type GetAppSignInPolicy struct{}

func (GetAppSignInPolicy) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetAppSignInPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetAppSignInPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetAppSignInPolicy) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetBrowserDeviceContext は操作 GetBrowserDeviceContext が宣言した状態コードの応答だけを書く。
type GetBrowserDeviceContext struct{}

func (GetBrowserDeviceContext) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// GetBrowserTransaction は操作 GetBrowserTransaction が宣言した状態コードの応答だけを書く。
type GetBrowserTransaction struct{}

func (GetBrowserTransaction) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetBrowserTransaction) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (GetBrowserTransaction) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

// GetDirectoryConnector は操作 GetDirectoryConnector が宣言した状態コードの応答だけを書く。
type GetDirectoryConnector struct{}

func (GetDirectoryConnector) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetDirectoryConnector) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetDirectoryConnector) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetDirectoryConnector) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetDirectoryIngestionRun は操作 GetDirectoryIngestionRun が宣言した状態コードの応答だけを書く。
type GetDirectoryIngestionRun struct{}

func (GetDirectoryIngestionRun) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetDirectoryIngestionRun) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetDirectoryIngestionRun) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetDirectoryIngestionRun) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetEmailVerificationContext は操作 GetEmailVerificationContext が宣言した状態コードの応答だけを書く。
type GetEmailVerificationContext struct{}

func (GetEmailVerificationContext) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// GetEntraFederationDomain は操作 GetEntraFederationDomain が宣言した状態コードの応答だけを書く。
type GetEntraFederationDomain struct{}

func (GetEntraFederationDomain) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetEntraFederationDomain) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetEntraFederationDomain) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetEntraFederationDomain) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetGroup は操作 GetGroup が宣言した状態コードの応答だけを書く。
type GetGroup struct{}

func (GetGroup) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetGroup) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetGroup) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetGroup) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetGroupExport は操作 GetGroupExport が宣言した状態コードの応答だけを書く。
type GetGroupExport struct{}

func (GetGroupExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetGroupExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetGroupExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetGroupExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (GetGroupExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (GetGroupExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// GetGroupMemberExport は操作 GetGroupMemberExport が宣言した状態コードの応答だけを書く。
type GetGroupMemberExport struct{}

func (GetGroupMemberExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetGroupMemberExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetGroupMemberExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetGroupMemberExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (GetGroupMemberExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (GetGroupMemberExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// GetJob は操作 GetJob が宣言した状態コードの応答だけを書く。
type GetJob struct{}

func (GetJob) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetJob) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetJob) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetJob) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetJwks は操作 GetJwks が宣言した状態コードの応答だけを書く。
type GetJwks struct{}

func (GetJwks) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// GetLifecycleWorkflow は操作 GetLifecycleWorkflow が宣言した状態コードの応答だけを書く。
type GetLifecycleWorkflow struct{}

func (GetLifecycleWorkflow) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetLifecycleWorkflow) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (GetLifecycleWorkflow) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetLifecycleWorkflow) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetLifecycleWorkflowRun は操作 GetLifecycleWorkflowRun が宣言した状態コードの応答だけを書く。
type GetLifecycleWorkflowRun struct{}

func (GetLifecycleWorkflowRun) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetLifecycleWorkflowRun) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (GetLifecycleWorkflowRun) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetLifecycleWorkflowRun) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetMyApplicationOrder は操作 GetMyApplicationOrder が宣言した状態コードの応答だけを書く。
type GetMyApplicationOrder struct{}

func (GetMyApplicationOrder) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetMyApplicationOrder) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetMyApplicationOrder) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetMyNotificationPreferences は操作 GetMyNotificationPreferences が宣言した状態コードの応答だけを書く。
type GetMyNotificationPreferences struct{}

func (GetMyNotificationPreferences) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetMyNotificationPreferences) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetMyNotificationPreferences) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetNegotiateAvailability は操作 GetNegotiateAvailability が宣言した状態コードの応答だけを書く。
type GetNegotiateAvailability struct{}

func (GetNegotiateAvailability) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// GetNotificationTemplate は操作 GetNotificationTemplate が宣言した状態コードの応答だけを書く。
type GetNotificationTemplate struct{}

func (GetNotificationTemplate) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetNotificationTemplate) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (GetNotificationTemplate) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetNotificationTemplate) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetOauthAuthorizationServer は操作 GetOauthAuthorizationServer が宣言した状態コードの応答だけを書く。
type GetOauthAuthorizationServer struct{}

func (GetOauthAuthorizationServer) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// GetOpenidConfiguration は操作 GetOpenidConfiguration が宣言した状態コードの応答だけを書く。
type GetOpenidConfiguration struct{}

func (GetOpenidConfiguration) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// GetPasswordResetContext は操作 GetPasswordResetContext が宣言した状態コードの応答だけを書く。
type GetPasswordResetContext struct{}

func (GetPasswordResetContext) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// GetProtectedResourceMetadata は操作 GetProtectedResourceMetadata が宣言した状態コードの応答だけを書く。
type GetProtectedResourceMetadata struct{}

func (GetProtectedResourceMetadata) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetProtectedResourceMetadata) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

// GetProvisioningConnection は操作 GetProvisioningConnection が宣言した状態コードの応答だけを書く。
type GetProvisioningConnection struct{}

func (GetProvisioningConnection) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetProvisioningConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetProvisioningConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetProvisioningConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetProvisioningTask は操作 GetProvisioningTask が宣言した状態コードの応答だけを書く。
type GetProvisioningTask struct{}

func (GetProvisioningTask) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetProvisioningTask) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetProvisioningTask) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetProvisioningTask) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetScimGroup は操作 GetScimGroup が宣言した状態コードの応答だけを書く。
type GetScimGroup struct{}

func (GetScimGroup) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetScimGroup) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetScimGroup) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetScimGroup) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetScimResourceTypes は操作 GetScimResourceTypes が宣言した状態コードの応答だけを書く。
type GetScimResourceTypes struct{}

func (GetScimResourceTypes) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetScimResourceTypes) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetScimResourceTypes) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetScimSchemas は操作 GetScimSchemas が宣言した状態コードの応答だけを書く。
type GetScimSchemas struct{}

func (GetScimSchemas) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetScimSchemas) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetScimSchemas) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetScimServiceProviderConfig は操作 GetScimServiceProviderConfig が宣言した状態コードの応答だけを書く。
type GetScimServiceProviderConfig struct{}

func (GetScimServiceProviderConfig) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetScimServiceProviderConfig) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetScimServiceProviderConfig) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetScimUser は操作 GetScimUser が宣言した状態コードの応答だけを書く。
type GetScimUser struct{}

func (GetScimUser) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetScimUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetScimUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetScimUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetSsfStream は操作 GetSsfStream が宣言した状態コードの応答だけを書く。
type GetSsfStream struct{}

func (GetSsfStream) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetSsfStream) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetSsfStream) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetSsfStream) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetSsfTransmitterConfiguration は操作 GetSsfTransmitterConfiguration が宣言した状態コードの応答だけを書く。
type GetSsfTransmitterConfiguration struct{}

func (GetSsfTransmitterConfiguration) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// GetSsfTransmitterPathConfiguration は操作 GetSsfTransmitterPathConfiguration が宣言した状態コードの応答だけを書く。
type GetSsfTransmitterPathConfiguration struct{}

func (GetSsfTransmitterPathConfiguration) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// GetSystemAuditEvent は操作 GetSystemAuditEvent が宣言した状態コードの応答だけを書く。
type GetSystemAuditEvent struct{}

func (GetSystemAuditEvent) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetSystemAuditEvent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetSystemAuditEvent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetSystemAuditEvent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (GetSystemAuditEvent) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

// GetSystemAuditExport は操作 GetSystemAuditExport が宣言した状態コードの応答だけを書く。
type GetSystemAuditExport struct{}

func (GetSystemAuditExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetSystemAuditExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetSystemAuditExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetSystemAuditExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (GetSystemAuditExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (GetSystemAuditExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// GetSystemJob は操作 GetSystemJob が宣言した状態コードの応答だけを書く。
type GetSystemJob struct{}

func (GetSystemJob) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetSystemJob) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetSystemJob) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetSystemJob) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetTenant は操作 GetTenant が宣言した状態コードの応答だけを書く。
type GetTenant struct{}

func (GetTenant) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetTenant) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetTenant) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetTenant) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetTenantBranding は操作 GetTenantBranding が宣言した状態コードの応答だけを書く。
type GetTenantBranding struct{}

func (GetTenantBranding) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetTenantBranding) Status304(c *echo.Context, body Body) error {
	return body.writeWith(c, 304)
}

// GetTenantBrandingAsset は操作 GetTenantBrandingAsset が宣言した状態コードの応答だけを書く。
type GetTenantBrandingAsset struct{}

func (GetTenantBrandingAsset) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetTenantBrandingAsset) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetTenantDefaultSignInPolicy は操作 GetTenantDefaultSignInPolicy が宣言した状態コードの応答だけを書く。
type GetTenantDefaultSignInPolicy struct{}

func (GetTenantDefaultSignInPolicy) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetTenantDefaultSignInPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetTenantDefaultSignInPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetTenantGroupAttributeSchema は操作 GetTenantGroupAttributeSchema が宣言した状態コードの応答だけを書く。
type GetTenantGroupAttributeSchema struct{}

func (GetTenantGroupAttributeSchema) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetTenantGroupAttributeSchema) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetTenantGroupAttributeSchema) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetTenantUserAttributeSchema は操作 GetTenantUserAttributeSchema が宣言した状態コードの応答だけを書く。
type GetTenantUserAttributeSchema struct{}

func (GetTenantUserAttributeSchema) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetTenantUserAttributeSchema) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetTenantUserAttributeSchema) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetUpstreamOAuthClientMetadataDocument は操作 GetUpstreamOAuthClientMetadataDocument が宣言した状態コードの応答だけを書く。
type GetUpstreamOAuthClientMetadataDocument struct{}

func (GetUpstreamOAuthClientMetadataDocument) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetUpstreamOAuthClientMetadataDocument) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetUpstreamOAuthConnector は操作 GetUpstreamOAuthConnector が宣言した状態コードの応答だけを書く。
type GetUpstreamOAuthConnector struct{}

func (GetUpstreamOAuthConnector) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetUpstreamOAuthConnector) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetUpstreamOAuthConnector) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetUpstreamOAuthConnector) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetUserExport は操作 GetUserExport が宣言した状態コードの応答だけを書く。
type GetUserExport struct{}

func (GetUserExport) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetUserExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetUserExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetUserExport) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (GetUserExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (GetUserExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// GetUserProfile は操作 GetUserProfile が宣言した状態コードの応答だけを書く。
type GetUserProfile struct{}

func (GetUserProfile) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetUserProfile) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetUserProfile) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetUserProfile) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetWagProvider は操作 GetWagProvider が宣言した状態コードの応答だけを書く。
type GetWagProvider struct{}

func (GetWagProvider) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetWagProvider) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetWagProvider) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetWagProvider) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GetWagSettings は操作 GetWagSettings が宣言した状態コードの応答だけを書く。
type GetWagSettings struct{}

func (GetWagSettings) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetWagSettings) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetWagSettings) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// GetWorkloadTrustBundle は操作 GetWorkloadTrustBundle が宣言した状態コードの応答だけを書く。
type GetWorkloadTrustBundle struct{}

func (GetWorkloadTrustBundle) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (GetWorkloadTrustBundle) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GetWorkloadTrustBundle) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GetWorkloadTrustBundle) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// GrantMyAgentDelegation は操作 GrantMyAgentDelegation が宣言した状態コードの応答だけを書く。
type GrantMyAgentDelegation struct{}

func (GrantMyAgentDelegation) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (GrantMyAgentDelegation) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (GrantMyAgentDelegation) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (GrantMyAgentDelegation) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (GrantMyAgentDelegation) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (GrantMyAgentDelegation) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// Health は操作 Health が宣言した状態コードの応答だけを書く。
type Health struct{}

func (Health) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// HostedMcpMetadata は操作 HostedMcpMetadata が宣言した状態コードの応答だけを書く。
type HostedMcpMetadata struct{}

func (HostedMcpMetadata) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (HostedMcpMetadata) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (HostedMcpMetadata) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// HostedMcpPathMetadata は操作 HostedMcpPathMetadata が宣言した状態コードの応答だけを書く。
type HostedMcpPathMetadata struct{}

func (HostedMcpPathMetadata) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (HostedMcpPathMetadata) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (HostedMcpPathMetadata) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// HostedMcpRequest は操作 HostedMcpRequest が宣言した状態コードの応答だけを書く。
type HostedMcpRequest struct{}

func (HostedMcpRequest) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (HostedMcpRequest) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (HostedMcpRequest) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (HostedMcpRequest) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (HostedMcpRequest) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (HostedMcpRequest) Status405(c *echo.Context, body Body) error {
	return body.writeWith(c, 405)
}

func (HostedMcpRequest) Status413(c *echo.Context, body Body) error {
	return body.writeWith(c, 413)
}

func (HostedMcpRequest) Status415(c *echo.Context, body Body) error {
	return body.writeWith(c, 415)
}

func (HostedMcpRequest) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

func (HostedMcpRequest) Status502(c *echo.Context, body Body) error {
	return body.writeWith(c, 502)
}

func (HostedMcpRequest) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// ImportAdminGroupMembers は操作 ImportAdminGroupMembers が宣言した状態コードの応答だけを書く。
type ImportAdminGroupMembers struct{}

func (ImportAdminGroupMembers) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (ImportAdminGroupMembers) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ImportAdminGroupMembers) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ImportAdminGroupMembers) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ImportAdminGroupMembers) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (ImportAdminGroupMembers) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// ImportAdminGroups は操作 ImportAdminGroups が宣言した状態コードの応答だけを書く。
type ImportAdminGroups struct{}

func (ImportAdminGroups) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (ImportAdminGroups) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ImportAdminGroups) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ImportAdminGroups) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ImportAdminGroups) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (ImportAdminGroups) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// ImportAdminUsers は操作 ImportAdminUsers が宣言した状態コードの応答だけを書く。
type ImportAdminUsers struct{}

func (ImportAdminUsers) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (ImportAdminUsers) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ImportAdminUsers) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ImportAdminUsers) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ImportAdminUsers) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (ImportAdminUsers) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// ImportAgentObservations は操作 ImportAgentObservations が宣言した状態コードの応答だけを書く。
type ImportAgentObservations struct{}

func (ImportAgentObservations) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ImportAgentObservations) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ImportAgentObservations) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ImportAgentObservations) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ImportAgentObservations) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (ImportAgentObservations) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// Introspect は操作 Introspect が宣言した状態コードの応答だけを書く。
type Introspect struct{}

func (Introspect) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (Introspect) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (Introspect) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

// IssueApiToken は操作 IssueApiToken が宣言した状態コードの応答だけを書く。
type IssueApiToken struct{}

func (IssueApiToken) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (IssueApiToken) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (IssueApiToken) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (IssueApiToken) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (IssueApiToken) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (IssueApiToken) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// IssueApplicationClientSecret は操作 IssueApplicationClientSecret が宣言した状態コードの応答だけを書く。
type IssueApplicationClientSecret struct{}

func (IssueApplicationClientSecret) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (IssueApplicationClientSecret) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (IssueApplicationClientSecret) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (IssueApplicationClientSecret) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (IssueApplicationClientSecret) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (IssueApplicationClientSecret) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (IssueApplicationClientSecret) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// IssueMfaEnrollmentBypass は操作 IssueMfaEnrollmentBypass が宣言した状態コードの応答だけを書く。
type IssueMfaEnrollmentBypass struct{}

func (IssueMfaEnrollmentBypass) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (IssueMfaEnrollmentBypass) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (IssueMfaEnrollmentBypass) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (IssueMfaEnrollmentBypass) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (IssueMfaEnrollmentBypass) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (IssueMfaEnrollmentBypass) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// IssuePersonalApiToken は操作 IssuePersonalApiToken が宣言した状態コードの応答だけを書く。
type IssuePersonalApiToken struct{}

func (IssuePersonalApiToken) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (IssuePersonalApiToken) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (IssuePersonalApiToken) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (IssuePersonalApiToken) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// KillAgent は操作 KillAgent が宣言した状態コードの応答だけを書く。
type KillAgent struct{}

func (KillAgent) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (KillAgent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (KillAgent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (KillAgent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (KillAgent) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// LinkExternalIdentity は操作 LinkExternalIdentity が宣言した状態コードの応答だけを書く。
type LinkExternalIdentity struct{}

func (LinkExternalIdentity) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (LinkExternalIdentity) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (LinkExternalIdentity) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (LinkExternalIdentity) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// LinkScimDirectoryUser は操作 LinkScimDirectoryUser が宣言した状態コードの応答だけを書く。
type LinkScimDirectoryUser struct{}

func (LinkScimDirectoryUser) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (LinkScimDirectoryUser) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (LinkScimDirectoryUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (LinkScimDirectoryUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (LinkScimDirectoryUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (LinkScimDirectoryUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// ListAccessReviewPlans は操作 ListAccessReviewPlans が宣言した状態コードの応答だけを書く。
type ListAccessReviewPlans struct{}

func (ListAccessReviewPlans) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAccessReviewPlans) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAccessReviewPlans) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAccessReviews は操作 ListAccessReviews が宣言した状態コードの応答だけを書く。
type ListAccessReviews struct{}

func (ListAccessReviews) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAccessReviews) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAccessReviews) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAccessReviews) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminAgentDelegations は操作 ListAdminAgentDelegations が宣言した状態コードの応答だけを書く。
type ListAdminAgentDelegations struct{}

func (ListAdminAgentDelegations) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminAgentDelegations) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAdminAgentDelegations) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminAgentDelegations) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminApplications は操作 ListAdminApplications が宣言した状態コードの応答だけを書く。
type ListAdminApplications struct{}

func (ListAdminApplications) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminApplications) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAdminApplications) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminApplications) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminAuditEvents は操作 ListAdminAuditEvents が宣言した状態コードの応答だけを書く。
type ListAdminAuditEvents struct{}

func (ListAdminAuditEvents) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminAuditEvents) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAdminAuditEvents) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminAuditEvents) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListAdminAuditEvents) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

// ListAdminAuditExports は操作 ListAdminAuditExports が宣言した状態コードの応答だけを書く。
type ListAdminAuditExports struct{}

func (ListAdminAuditExports) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminAuditExports) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminAuditExports) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListAdminAuditExports) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (ListAdminAuditExports) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// ListAdminConsents は操作 ListAdminConsents が宣言した状態コードの応答だけを書く。
type ListAdminConsents struct{}

func (ListAdminConsents) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminConsents) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAdminConsents) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminConsents) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminCrossAppAccessIssuePolicies は操作 ListAdminCrossAppAccessIssuePolicies が宣言した状態コードの応答だけを書く。
type ListAdminCrossAppAccessIssuePolicies struct{}

func (ListAdminCrossAppAccessIssuePolicies) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminCrossAppAccessIssuePolicies) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminCrossAppAccessIssuePolicies) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminCrossAppAccessRedeemPolicies は操作 ListAdminCrossAppAccessRedeemPolicies が宣言した状態コードの応答だけを書く。
type ListAdminCrossAppAccessRedeemPolicies struct{}

func (ListAdminCrossAppAccessRedeemPolicies) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminCrossAppAccessRedeemPolicies) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminCrossAppAccessRedeemPolicies) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminKeys は操作 ListAdminKeys が宣言した状態コードの応答だけを書く。
type ListAdminKeys struct{}

func (ListAdminKeys) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminKeys) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAdminKeys) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminKeys) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminMcpGateways は操作 ListAdminMcpGateways が宣言した状態コードの応答だけを書く。
type ListAdminMcpGateways struct{}

func (ListAdminMcpGateways) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminMcpGateways) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminMcpGateways) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminMcpResourceServers は操作 ListAdminMcpResourceServers が宣言した状態コードの応答だけを書く。
type ListAdminMcpResourceServers struct{}

func (ListAdminMcpResourceServers) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminMcpResourceServers) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminMcpResourceServers) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminOAuth2Clients は操作 ListAdminOAuth2Clients が宣言した状態コードの応答だけを書く。
type ListAdminOAuth2Clients struct{}

func (ListAdminOAuth2Clients) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminOAuth2Clients) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAdminOAuth2Clients) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminOAuth2Clients) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminRolePolicies は操作 ListAdminRolePolicies が宣言した状態コードの応答だけを書く。
type ListAdminRolePolicies struct{}

func (ListAdminRolePolicies) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminRolePolicies) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminRolePolicies) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAdminUsers は操作 ListAdminUsers が宣言した状態コードの応答だけを書く。
type ListAdminUsers struct{}

func (ListAdminUsers) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAdminUsers) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAdminUsers) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAdminUsers) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAgentInventory は操作 ListAgentInventory が宣言した状態コードの応答だけを書く。
type ListAgentInventory struct{}

func (ListAgentInventory) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAgentInventory) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAgentInventory) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAgentInventory) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAgentObservations は操作 ListAgentObservations が宣言した状態コードの応答だけを書く。
type ListAgentObservations struct{}

func (ListAgentObservations) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAgentObservations) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAgentObservations) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAgentObservations) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAgents は操作 ListAgents が宣言した状態コードの応答だけを書く。
type ListAgents struct{}

func (ListAgents) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAgents) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAgents) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAgents) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAgentWorkloadBindings は操作 ListAgentWorkloadBindings が宣言した状態コードの応答だけを書く。
type ListAgentWorkloadBindings struct{}

func (ListAgentWorkloadBindings) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAgentWorkloadBindings) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAgentWorkloadBindings) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListAgentWorkloadBindings) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ListApiTokens は操作 ListApiTokens が宣言した状態コードの応答だけを書く。
type ListApiTokens struct{}

func (ListApiTokens) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListApiTokens) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListApiTokens) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListApplicationAssignments は操作 ListApplicationAssignments が宣言した状態コードの応答だけを書く。
type ListApplicationAssignments struct{}

func (ListApplicationAssignments) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListApplicationAssignments) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListApplicationAssignments) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListApplicationAssignments) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListApplicationAssignments) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ListApplicationCategories は操作 ListApplicationCategories が宣言した状態コードの応答だけを書く。
type ListApplicationCategories struct{}

func (ListApplicationCategories) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListApplicationCategories) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListApplicationCategories) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListApplicationTemplates は操作 ListApplicationTemplates が宣言した状態コードの応答だけを書く。
type ListApplicationTemplates struct{}

func (ListApplicationTemplates) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListApplicationTemplates) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListApplicationTemplates) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListAuthenticationEventBuckets は操作 ListAuthenticationEventBuckets が宣言した状態コードの応答だけを書く。
type ListAuthenticationEventBuckets struct{}

func (ListAuthenticationEventBuckets) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListAuthenticationEventBuckets) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListAuthenticationEventBuckets) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListAuthenticationEventBuckets) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListDelegableAgents は操作 ListDelegableAgents が宣言した状態コードの応答だけを書く。
type ListDelegableAgents struct{}

func (ListDelegableAgents) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListDelegableAgents) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListDelegableAgents) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListDirectoryConnectors は操作 ListDirectoryConnectors が宣言した状態コードの応答だけを書く。
type ListDirectoryConnectors struct{}

func (ListDirectoryConnectors) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListDirectoryConnectors) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListDirectoryConnectors) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListDirectoryIngestionCandidates は操作 ListDirectoryIngestionCandidates が宣言した状態コードの応答だけを書く。
type ListDirectoryIngestionCandidates struct{}

func (ListDirectoryIngestionCandidates) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListDirectoryIngestionCandidates) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListDirectoryIngestionCandidates) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListDirectoryIngestionCandidates) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListDirectoryIngestionCandidates) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ListDirectoryIngestionRuns は操作 ListDirectoryIngestionRuns が宣言した状態コードの応答だけを書く。
type ListDirectoryIngestionRuns struct{}

func (ListDirectoryIngestionRuns) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListDirectoryIngestionRuns) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListDirectoryIngestionRuns) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListDirectoryIngestionRuns) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ListEntraFederationDomains は操作 ListEntraFederationDomains が宣言した状態コードの応答だけを書く。
type ListEntraFederationDomains struct{}

func (ListEntraFederationDomains) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListEntraFederationDomains) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListEntraFederationDomains) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListEntraFederationDomains) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ListGroupExports は操作 ListGroupExports が宣言した状態コードの応答だけを書く。
type ListGroupExports struct{}

func (ListGroupExports) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListGroupExports) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListGroupExports) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListGroupExports) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (ListGroupExports) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// ListGroupMemberExports は操作 ListGroupMemberExports が宣言した状態コードの応答だけを書く。
type ListGroupMemberExports struct{}

func (ListGroupMemberExports) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListGroupMemberExports) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListGroupMemberExports) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListGroupMemberExports) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (ListGroupMemberExports) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// ListGroups は操作 ListGroups が宣言した状態コードの応答だけを書く。
type ListGroups struct{}

func (ListGroups) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListGroups) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListGroups) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListGroups) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListIdentityProviderConnections は操作 ListIdentityProviderConnections が宣言した状態コードの応答だけを書く。
type ListIdentityProviderConnections struct{}

func (ListIdentityProviderConnections) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListIdentityProviderConnections) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListIdentityProviderConnections) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListJobs は操作 ListJobs が宣言した状態コードの応答だけを書く。
type ListJobs struct{}

func (ListJobs) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListJobs) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListJobs) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListJobs) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListLifecycleWorkflowRuns は操作 ListLifecycleWorkflowRuns が宣言した状態コードの応答だけを書く。
type ListLifecycleWorkflowRuns struct{}

func (ListLifecycleWorkflowRuns) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListLifecycleWorkflowRuns) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListLifecycleWorkflowRuns) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListLifecycleWorkflowRuns) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListLifecycleWorkflows は操作 ListLifecycleWorkflows が宣言した状態コードの応答だけを書く。
type ListLifecycleWorkflows struct{}

func (ListLifecycleWorkflows) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListLifecycleWorkflows) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListLifecycleWorkflows) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListLinkedExternalIdentities は操作 ListLinkedExternalIdentities が宣言した状態コードの応答だけを書く。
type ListLinkedExternalIdentities struct{}

func (ListLinkedExternalIdentities) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListLinkedExternalIdentities) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListLinkedExternalIdentities) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListMcpAssignments は操作 ListMcpAssignments が宣言した状態コードの応答だけを書く。
type ListMcpAssignments struct{}

func (ListMcpAssignments) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListMcpAssignments) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListMcpAssignments) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListMcpAssignments) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListMyAccessReviews は操作 ListMyAccessReviews が宣言した状態コードの応答だけを書く。
type ListMyAccessReviews struct{}

func (ListMyAccessReviews) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListMyAccessReviews) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListMyAccessReviews) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListMyAgentDelegations は操作 ListMyAgentDelegations が宣言した状態コードの応答だけを書く。
type ListMyAgentDelegations struct{}

func (ListMyAgentDelegations) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListMyAgentDelegations) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListMyAgentDelegations) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListMyApplications は操作 ListMyApplications が宣言した状態コードの応答だけを書く。
type ListMyApplications struct{}

func (ListMyApplications) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListMyApplications) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListMyApplications) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListMyApprovalRequests は操作 ListMyApprovalRequests が宣言した状態コードの応答だけを書く。
type ListMyApprovalRequests struct{}

func (ListMyApprovalRequests) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListMyApprovalRequests) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListMyApprovalRequests) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListMyConsents は操作 ListMyConsents が宣言した状態コードの応答だけを書く。
type ListMyConsents struct{}

func (ListMyConsents) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListMyConsents) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListMyConsents) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListMySessions は操作 ListMySessions が宣言した状態コードの応答だけを書く。
type ListMySessions struct{}

func (ListMySessions) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListMySessions) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListMySessions) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListMySignInActivity は操作 ListMySignInActivity が宣言した状態コードの応答だけを書く。
type ListMySignInActivity struct{}

func (ListMySignInActivity) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListMySignInActivity) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListMySignInActivity) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListMyTrustedDevices は操作 ListMyTrustedDevices が宣言した状態コードの応答だけを書く。
type ListMyTrustedDevices struct{}

func (ListMyTrustedDevices) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListMyTrustedDevices) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListMyTrustedDevices) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListMyUpstreamOAuthConnections は操作 ListMyUpstreamOAuthConnections が宣言した状態コードの応答だけを書く。
type ListMyUpstreamOAuthConnections struct{}

func (ListMyUpstreamOAuthConnections) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListMyUpstreamOAuthConnections) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListMyUpstreamOAuthConnections) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListNotificationTemplates は操作 ListNotificationTemplates が宣言した状態コードの応答だけを書く。
type ListNotificationTemplates struct{}

func (ListNotificationTemplates) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListNotificationTemplates) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListNotificationTemplates) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListPersonalApiTokens は操作 ListPersonalApiTokens が宣言した状態コードの応答だけを書く。
type ListPersonalApiTokens struct{}

func (ListPersonalApiTokens) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListPersonalApiTokens) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListPersonalApiTokens) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListProvisioningTasks は操作 ListProvisioningTasks が宣言した状態コードの応答だけを書く。
type ListProvisioningTasks struct{}

func (ListProvisioningTasks) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListProvisioningTasks) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListProvisioningTasks) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListProvisioningTasks) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListRoleDefinitions は操作 ListRoleDefinitions が宣言した状態コードの応答だけを書く。
type ListRoleDefinitions struct{}

func (ListRoleDefinitions) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListRoleDefinitions) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListRoleDefinitions) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListSamlIdentityProviderProfiles は操作 ListSamlIdentityProviderProfiles が宣言した状態コードの応答だけを書く。
type ListSamlIdentityProviderProfiles struct{}

func (ListSamlIdentityProviderProfiles) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListSamlIdentityProviderProfiles) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListSamlIdentityProviderProfiles) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListSamlServiceProviders は操作 ListSamlServiceProviders が宣言した状態コードの応答だけを書く。
type ListSamlServiceProviders struct{}

func (ListSamlServiceProviders) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListSamlServiceProviders) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListSamlServiceProviders) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListScimGroups は操作 ListScimGroups が宣言した状態コードの応答だけを書く。
type ListScimGroups struct{}

func (ListScimGroups) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListScimGroups) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListScimGroups) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListScimGroups) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListScimUsers は操作 ListScimUsers が宣言した状態コードの応答だけを書く。
type ListScimUsers struct{}

func (ListScimUsers) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListScimUsers) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListScimUsers) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListScimUsers) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListSecurityEventDeliveries は操作 ListSecurityEventDeliveries が宣言した状態コードの応答だけを書く。
type ListSecurityEventDeliveries struct{}

func (ListSecurityEventDeliveries) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListSecurityEventDeliveries) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListSecurityEventDeliveries) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListSecurityEventDeliveries) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ListSessions は操作 ListSessions が宣言した状態コードの応答だけを書く。
type ListSessions struct{}

func (ListSessions) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListSessions) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListSessions) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListSsfStreams は操作 ListSsfStreams が宣言した状態コードの応答だけを書く。
type ListSsfStreams struct{}

func (ListSsfStreams) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListSsfStreams) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListSsfStreams) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListSystemAuditEvents は操作 ListSystemAuditEvents が宣言した状態コードの応答だけを書く。
type ListSystemAuditEvents struct{}

func (ListSystemAuditEvents) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListSystemAuditEvents) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListSystemAuditEvents) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListSystemAuditEvents) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListSystemAuditEvents) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

// ListSystemAuditExports は操作 ListSystemAuditExports が宣言した状態コードの応答だけを書く。
type ListSystemAuditExports struct{}

func (ListSystemAuditExports) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListSystemAuditExports) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListSystemAuditExports) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListSystemAuditExports) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (ListSystemAuditExports) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// ListSystemJobs は操作 ListSystemJobs が宣言した状態コードの応答だけを書く。
type ListSystemJobs struct{}

func (ListSystemJobs) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListSystemJobs) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListSystemJobs) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListSystemJobs) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListTenantDataKeyHealth は操作 ListTenantDataKeyHealth が宣言した状態コードの応答だけを書く。
type ListTenantDataKeyHealth struct{}

func (ListTenantDataKeyHealth) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListTenantDataKeyHealth) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListTenantDataKeyHealth) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListTenantJwks は操作 ListTenantJwks が宣言した状態コードの応答だけを書く。
type ListTenantJwks struct{}

func (ListTenantJwks) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// ListTenantKeyHealth は操作 ListTenantKeyHealth が宣言した状態コードの応答だけを書く。
type ListTenantKeyHealth struct{}

func (ListTenantKeyHealth) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListTenantKeyHealth) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListTenantKeyHealth) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListTenantProvisioningConnections は操作 ListTenantProvisioningConnections が宣言した状態コードの応答だけを書く。
type ListTenantProvisioningConnections struct{}

func (ListTenantProvisioningConnections) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListTenantProvisioningConnections) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListTenantProvisioningConnections) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListTenants は操作 ListTenants が宣言した状態コードの応答だけを書く。
type ListTenants struct{}

func (ListTenants) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListTenants) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListTenants) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListTenants) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListUpstreamOAuthConnectors は操作 ListUpstreamOAuthConnectors が宣言した状態コードの応答だけを書く。
type ListUpstreamOAuthConnectors struct{}

func (ListUpstreamOAuthConnectors) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListUpstreamOAuthConnectors) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListUpstreamOAuthConnectors) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListUserExports は操作 ListUserExports が宣言した状態コードの応答だけを書く。
type ListUserExports struct{}

func (ListUserExports) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListUserExports) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListUserExports) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListUserExports) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (ListUserExports) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// ListUserGroups は操作 ListUserGroups が宣言した状態コードの応答だけを書く。
type ListUserGroups struct{}

func (ListUserGroups) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListUserGroups) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ListUserGroups) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListUserGroups) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ListUserGroups) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ListUserSignInActivity は操作 ListUserSignInActivity が宣言した状態コードの応答だけを書く。
type ListUserSignInActivity struct{}

func (ListUserSignInActivity) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListUserSignInActivity) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListUserSignInActivity) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListWagProviders は操作 ListWagProviders が宣言した状態コードの応答だけを書く。
type ListWagProviders struct{}

func (ListWagProviders) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListWagProviders) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListWagProviders) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListWorkloadTrustBundles は操作 ListWorkloadTrustBundles が宣言した状態コードの応答だけを書く。
type ListWorkloadTrustBundles struct{}

func (ListWorkloadTrustBundles) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListWorkloadTrustBundles) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListWorkloadTrustBundles) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ListWsFedRelyingParties は操作 ListWsFedRelyingParties が宣言した状態コードの応答だけを書く。
type ListWsFedRelyingParties struct{}

func (ListWsFedRelyingParties) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ListWsFedRelyingParties) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ListWsFedRelyingParties) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// LivenessProbe は操作 LivenessProbe が宣言した状態コードの応答だけを書く。
type LivenessProbe struct{}

func (LivenessProbe) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// MetricsExposition は操作 MetricsExposition が宣言した状態コードの応答だけを書く。
type MetricsExposition struct{}

func (MetricsExposition) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (MetricsExposition) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// PatchScimGroup は操作 PatchScimGroup が宣言した状態コードの応答だけを書く。
type PatchScimGroup struct{}

func (PatchScimGroup) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PatchScimGroup) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PatchScimGroup) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PatchScimGroup) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PatchScimGroup) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (PatchScimGroup) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// PatchScimUser は操作 PatchScimUser が宣言した状態コードの応答だけを書く。
type PatchScimUser struct{}

func (PatchScimUser) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PatchScimUser) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PatchScimUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PatchScimUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PatchScimUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (PatchScimUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// PollDirectoryPasswordChallenge は操作 PollDirectoryPasswordChallenge が宣言した状態コードの応答だけを書く。
type PollDirectoryPasswordChallenge struct{}

func (PollDirectoryPasswordChallenge) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PollDirectoryPasswordChallenge) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (PollDirectoryPasswordChallenge) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PollDirectoryPasswordChallenge) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// PostAuthorize は操作 PostAuthorize が宣言した状態コードの応答だけを書く。
type PostAuthorize struct{}

func (PostAuthorize) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PostAuthorize) Status302(c *echo.Context, body Body) error {
	return body.writeWith(c, 302)
}

func (PostAuthorize) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (PostAuthorize) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PostAuthorize) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PostAuthorize) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PostAuthorize) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// PostEndSession は操作 PostEndSession が宣言した状態コードの応答だけを書く。
type PostEndSession struct{}

func (PostEndSession) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PostEndSession) Status302(c *echo.Context, body Body) error {
	return body.writeWith(c, 302)
}

func (PostEndSession) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (PostEndSession) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

// PostSamlSingleLogout は操作 PostSamlSingleLogout が宣言した状態コードの応答だけを書く。
type PostSamlSingleLogout struct{}

func (PostSamlSingleLogout) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PostSamlSingleLogout) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (PostSamlSingleLogout) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PostSamlSingleLogout) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// PostSamlSingleLogoutDefault は操作 PostSamlSingleLogoutDefault が宣言した状態コードの応答だけを書く。
type PostSamlSingleLogoutDefault struct{}

func (PostSamlSingleLogoutDefault) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PostSamlSingleLogoutDefault) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (PostSamlSingleLogoutDefault) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PostSamlSingleLogoutDefault) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// PostSamlSingleSignOn は操作 PostSamlSingleSignOn が宣言した状態コードの応答だけを書く。
type PostSamlSingleSignOn struct{}

func (PostSamlSingleSignOn) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PostSamlSingleSignOn) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (PostSamlSingleSignOn) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PostSamlSingleSignOn) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PostSamlSingleSignOn) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// PostSamlSingleSignOnDefault は操作 PostSamlSingleSignOnDefault が宣言した状態コードの応答だけを書く。
type PostSamlSingleSignOnDefault struct{}

func (PostSamlSingleSignOnDefault) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PostSamlSingleSignOnDefault) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (PostSamlSingleSignOnDefault) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PostSamlSingleSignOnDefault) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PostSamlSingleSignOnDefault) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// PostUserInfo は操作 PostUserInfo が宣言した状態コードの応答だけを書く。
type PostUserInfo struct{}

func (PostUserInfo) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PostUserInfo) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PostUserInfo) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PostUserInfo) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PostUserInfo) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// PreviewAgentWorkloadBindings は操作 PreviewAgentWorkloadBindings が宣言した状態コードの応答だけを書く。
type PreviewAgentWorkloadBindings struct{}

func (PreviewAgentWorkloadBindings) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PreviewAgentWorkloadBindings) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PreviewAgentWorkloadBindings) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PreviewAgentWorkloadBindings) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PreviewAgentWorkloadBindings) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// PreviewDynamicGroupRule は操作 PreviewDynamicGroupRule が宣言した状態コードの応答だけを書く。
type PreviewDynamicGroupRule struct{}

func (PreviewDynamicGroupRule) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PreviewDynamicGroupRule) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PreviewDynamicGroupRule) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PreviewDynamicGroupRule) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PreviewDynamicGroupRule) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (PreviewDynamicGroupRule) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// PreviewIdentityProviderMapping は操作 PreviewIdentityProviderMapping が宣言した状態コードの応答だけを書く。
type PreviewIdentityProviderMapping struct{}

func (PreviewIdentityProviderMapping) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PreviewIdentityProviderMapping) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PreviewIdentityProviderMapping) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PreviewIdentityProviderMapping) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PreviewIdentityProviderMapping) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// PreviewIdentityProviderMetadata は操作 PreviewIdentityProviderMetadata が宣言した状態コードの応答だけを書く。
type PreviewIdentityProviderMetadata struct{}

func (PreviewIdentityProviderMetadata) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PreviewIdentityProviderMetadata) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PreviewIdentityProviderMetadata) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PreviewIdentityProviderMetadata) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// PreviewNotificationTemplate は操作 PreviewNotificationTemplate が宣言した状態コードの応答だけを書く。
type PreviewNotificationTemplate struct{}

func (PreviewNotificationTemplate) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PreviewNotificationTemplate) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PreviewNotificationTemplate) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PreviewNotificationTemplate) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ProvisionOnDemand は操作 ProvisionOnDemand が宣言した状態コードの応答だけを書く。
type ProvisionOnDemand struct{}

func (ProvisionOnDemand) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (ProvisionOnDemand) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ProvisionOnDemand) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ProvisionOnDemand) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ProvisionOnDemand) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ProvisionOnDemand) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// PublishDefaultSamlMetadata は操作 PublishDefaultSamlMetadata が宣言した状態コードの応答だけを書く。
type PublishDefaultSamlMetadata struct{}

func (PublishDefaultSamlMetadata) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PublishDefaultSamlMetadata) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// PublishSamlMetadata は操作 PublishSamlMetadata が宣言した状態コードの応答だけを書く。
type PublishSamlMetadata struct{}

func (PublishSamlMetadata) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PublishSamlMetadata) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// PublishWsFederationMetadata は操作 PublishWsFederationMetadata が宣言した状態コードの応答だけを書く。
type PublishWsFederationMetadata struct{}

func (PublishWsFederationMetadata) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

// PushAuthorizationRequest は操作 PushAuthorizationRequest が宣言した状態コードの応答だけを書く。
type PushAuthorizationRequest struct{}

func (PushAuthorizationRequest) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (PushAuthorizationRequest) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PushAuthorizationRequest) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PushAuthorizationRequest) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// PutAdminAgentGuardrailDefault は操作 PutAdminAgentGuardrailDefault が宣言した状態コードの応答だけを書く。
type PutAdminAgentGuardrailDefault struct{}

func (PutAdminAgentGuardrailDefault) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PutAdminAgentGuardrailDefault) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PutAdminAgentGuardrailDefault) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PutAdminAgentGuardrailDefault) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PutAdminAgentGuardrailDefault) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// PutAdminAgentGuardrailPolicy は操作 PutAdminAgentGuardrailPolicy が宣言した状態コードの応答だけを書く。
type PutAdminAgentGuardrailPolicy struct{}

func (PutAdminAgentGuardrailPolicy) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PutAdminAgentGuardrailPolicy) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PutAdminAgentGuardrailPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PutAdminAgentGuardrailPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (PutAdminAgentGuardrailPolicy) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (PutAdminAgentGuardrailPolicy) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// PutWagSettings は操作 PutWagSettings が宣言した状態コードの応答だけを書く。
type PutWagSettings struct{}

func (PutWagSettings) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (PutWagSettings) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (PutWagSettings) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (PutWagSettings) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ReadinessProbe は操作 ReadinessProbe が宣言した状態コードの応答だけを書く。
type ReadinessProbe struct{}

func (ReadinessProbe) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ReadinessProbe) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// ReadSsfStreamConfiguration は操作 ReadSsfStreamConfiguration が宣言した状態コードの応答だけを書く。
type ReadSsfStreamConfiguration struct{}

func (ReadSsfStreamConfiguration) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ReadSsfStreamConfiguration) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ReadSsfStreamConfiguration) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ReadSsfStreamConfiguration) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ReadSsfStreamStatus は操作 ReadSsfStreamStatus が宣言した状態コードの応答だけを書く。
type ReadSsfStreamStatus struct{}

func (ReadSsfStreamStatus) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ReadSsfStreamStatus) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ReadSsfStreamStatus) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ReadSsfStreamStatus) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ReceiveSecurityEvent は操作 ReceiveSecurityEvent が宣言した状態コードの応答だけを書く。
type ReceiveSecurityEvent struct{}

func (ReceiveSecurityEvent) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (ReceiveSecurityEvent) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ReceiveSecurityEvent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ReceiveSecurityEvent) Status413(c *echo.Context, body Body) error {
	return body.writeWith(c, 413)
}

// RecordEntraFederationObservation は操作 RecordEntraFederationObservation が宣言した状態コードの応答だけを書く。
type RecordEntraFederationObservation struct{}

func (RecordEntraFederationObservation) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RecordEntraFederationObservation) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RecordEntraFederationObservation) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RecordEntraFederationObservation) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RecordEntraFederationObservation) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RecordEntraFederationObservation) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// RedeliverDeadLetteredDeliveries は操作 RedeliverDeadLetteredDeliveries が宣言した状態コードの応答だけを書く。
type RedeliverDeadLetteredDeliveries struct{}

func (RedeliverDeadLetteredDeliveries) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RedeliverDeadLetteredDeliveries) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RedeliverDeadLetteredDeliveries) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RedeliverDeadLetteredDeliveries) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RedeliverDeadLetteredDeliveries) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// RefreshWorkloadTrustBundleJWKS は操作 RefreshWorkloadTrustBundleJWKS が宣言した状態コードの応答だけを書く。
type RefreshWorkloadTrustBundleJWKS struct{}

func (RefreshWorkloadTrustBundleJWKS) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RefreshWorkloadTrustBundleJWKS) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RefreshWorkloadTrustBundleJWKS) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RefreshWorkloadTrustBundleJWKS) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RegisterAgent は操作 RegisterAgent が宣言した状態コードの応答だけを書く。
type RegisterAgent struct{}

func (RegisterAgent) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (RegisterAgent) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RegisterAgent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RegisterAgent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RegisterAgent) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (RegisterAgent) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// RegisterClient は操作 RegisterClient が宣言した状態コードの応答だけを書く。
type RegisterClient struct{}

func (RegisterClient) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (RegisterClient) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RegisterClient) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// RegisterDirectoryEncryptionCapability は操作 RegisterDirectoryEncryptionCapability が宣言した状態コードの応答だけを書く。
type RegisterDirectoryEncryptionCapability struct{}

func (RegisterDirectoryEncryptionCapability) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RegisterDirectoryEncryptionCapability) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RegisterDirectoryEncryptionCapability) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RegisterDirectoryEncryptionCapability) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// RegisterMicrosoft365Application は操作 RegisterMicrosoft365Application が宣言した状態コードの応答だけを書く。
type RegisterMicrosoft365Application struct{}

func (RegisterMicrosoft365Application) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (RegisterMicrosoft365Application) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RegisterMicrosoft365Application) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RegisterMicrosoft365Application) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RegisterMicrosoft365Application) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (RegisterMicrosoft365Application) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// RegisterProvisioningConnection は操作 RegisterProvisioningConnection が宣言した状態コードの応答だけを書く。
type RegisterProvisioningConnection struct{}

func (RegisterProvisioningConnection) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (RegisterProvisioningConnection) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RegisterProvisioningConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RegisterProvisioningConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RegisterProvisioningConnection) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// RegisterSamlServiceProvider は操作 RegisterSamlServiceProvider が宣言した状態コードの応答だけを書く。
type RegisterSamlServiceProvider struct{}

func (RegisterSamlServiceProvider) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RegisterSamlServiceProvider) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (RegisterSamlServiceProvider) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RegisterSamlServiceProvider) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RegisterSamlServiceProvider) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RegisterSamlServiceProvider) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// RegisterSsfReceiverStream は操作 RegisterSsfReceiverStream が宣言した状態コードの応答だけを書く。
type RegisterSsfReceiverStream struct{}

func (RegisterSsfReceiverStream) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (RegisterSsfReceiverStream) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RegisterSsfReceiverStream) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RegisterSsfReceiverStream) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RegisterSsfReceiverStream) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// RegisterSsfTransmitterStream は操作 RegisterSsfTransmitterStream が宣言した状態コードの応答だけを書く。
type RegisterSsfTransmitterStream struct{}

func (RegisterSsfTransmitterStream) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (RegisterSsfTransmitterStream) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RegisterSsfTransmitterStream) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RegisterSsfTransmitterStream) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RegisterSsfTransmitterStream) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// RegisterWorkloadTrustBundle は操作 RegisterWorkloadTrustBundle が宣言した状態コードの応答だけを書く。
type RegisterWorkloadTrustBundle struct{}

func (RegisterWorkloadTrustBundle) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (RegisterWorkloadTrustBundle) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RegisterWorkloadTrustBundle) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RegisterWorkloadTrustBundle) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RegisterWorkloadTrustBundle) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (RegisterWorkloadTrustBundle) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// RegisterWsFedRelyingParty は操作 RegisterWsFedRelyingParty が宣言した状態コードの応答だけを書く。
type RegisterWsFedRelyingParty struct{}

func (RegisterWsFedRelyingParty) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RegisterWsFedRelyingParty) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (RegisterWsFedRelyingParty) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RegisterWsFedRelyingParty) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RegisterWsFedRelyingParty) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RegisterWsFedRelyingParty) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// ReissueDirectoryConnectorEnrollment は操作 ReissueDirectoryConnectorEnrollment が宣言した状態コードの応答だけを書く。
type ReissueDirectoryConnectorEnrollment struct{}

func (ReissueDirectoryConnectorEnrollment) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (ReissueDirectoryConnectorEnrollment) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ReissueDirectoryConnectorEnrollment) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ReissueDirectoryConnectorEnrollment) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (ReissueDirectoryConnectorEnrollment) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// RemoveEntraFederationDomain は操作 RemoveEntraFederationDomain が宣言した状態コードの応答だけを書く。
type RemoveEntraFederationDomain struct{}

func (RemoveEntraFederationDomain) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RemoveEntraFederationDomain) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RemoveEntraFederationDomain) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RemoveEntraFederationDomain) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RemoveEntraFederationDomain) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// RemoveGroupAgentMember は操作 RemoveGroupAgentMember が宣言した状態コードの応答だけを書く。
type RemoveGroupAgentMember struct{}

func (RemoveGroupAgentMember) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RemoveGroupAgentMember) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RemoveGroupAgentMember) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RemoveGroupAgentMember) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RemoveGroupAgentMember) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// RemoveGroupMember は操作 RemoveGroupMember が宣言した状態コードの応答だけを書く。
type RemoveGroupMember struct{}

func (RemoveGroupMember) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RemoveGroupMember) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RemoveGroupMember) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RemoveGroupMember) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RemoveGroupMember) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// RemoveTotpFactor は操作 RemoveTotpFactor が宣言した状態コードの応答だけを書く。
type RemoveTotpFactor struct{}

func (RemoveTotpFactor) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RemoveTotpFactor) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RemoveTotpFactor) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RemoveTotpFactor) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RemoveTotpFactor) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RemoveWebAuthnCredential は操作 RemoveWebAuthnCredential が宣言した状態コードの応答だけを書く。
type RemoveWebAuthnCredential struct{}

func (RemoveWebAuthnCredential) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RemoveWebAuthnCredential) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RemoveWebAuthnCredential) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RemoveWebAuthnCredential) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RemoveWebAuthnCredential) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RemoveWebAuthnCredential) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// ReopenAgentObservation は操作 ReopenAgentObservation が宣言した状態コードの応答だけを書く。
type ReopenAgentObservation struct{}

func (ReopenAgentObservation) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ReopenAgentObservation) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ReopenAgentObservation) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ReopenAgentObservation) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ReorderMyApplications は操作 ReorderMyApplications が宣言した状態コードの応答だけを書く。
type ReorderMyApplications struct{}

func (ReorderMyApplications) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ReorderMyApplications) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ReorderMyApplications) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ReorderMyApplications) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ReplaceSsfStreamConfiguration は操作 ReplaceSsfStreamConfiguration が宣言した状態コードの応答だけを書く。
type ReplaceSsfStreamConfiguration struct{}

func (ReplaceSsfStreamConfiguration) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ReplaceSsfStreamConfiguration) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ReplaceSsfStreamConfiguration) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ReplaceSsfStreamConfiguration) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ReplaceSsfStreamConfiguration) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// ReportDirectoryConnectorHeartbeat は操作 ReportDirectoryConnectorHeartbeat が宣言した状態コードの応答だけを書く。
type ReportDirectoryConnectorHeartbeat struct{}

func (ReportDirectoryConnectorHeartbeat) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (ReportDirectoryConnectorHeartbeat) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

// RequestEmailChange は操作 RequestEmailChange が宣言した状態コードの応答だけを書く。
type RequestEmailChange struct{}

func (RequestEmailChange) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RequestEmailChange) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RequestEmailChange) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RequestEmailChange) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RequestEmailChange) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RequestEmailChange) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (RequestEmailChange) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (RequestEmailChange) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// RequestPasswordReset は操作 RequestPasswordReset が宣言した状態コードの応答だけを書く。
type RequestPasswordReset struct{}

func (RequestPasswordReset) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RequestPasswordReset) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RequestPasswordReset) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RequestPasswordReset) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// ResetNotificationTemplate は操作 ResetNotificationTemplate が宣言した状態コードの応答だけを書く。
type ResetNotificationTemplate struct{}

func (ResetNotificationTemplate) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ResetNotificationTemplate) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ResetNotificationTemplate) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ResetNotificationTemplate) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ResetNotificationTemplate) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// ResetPasswordWithToken は操作 ResetPasswordWithToken が宣言した状態コードの応答だけを書く。
type ResetPasswordWithToken struct{}

func (ResetPasswordWithToken) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ResetPasswordWithToken) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ResetPasswordWithToken) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ResetPasswordWithToken) Status410(c *echo.Context, body Body) error {
	return body.writeWith(c, 410)
}

func (ResetPasswordWithToken) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// ResetUserAuthenticators は操作 ResetUserAuthenticators が宣言した状態コードの応答だけを書く。
type ResetUserAuthenticators struct{}

func (ResetUserAuthenticators) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ResetUserAuthenticators) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ResetUserAuthenticators) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ResetUserAuthenticators) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ResetUserAuthenticators) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// RestoreAdminUser は操作 RestoreAdminUser が宣言した状態コードの応答だけを書く。
type RestoreAdminUser struct{}

func (RestoreAdminUser) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RestoreAdminUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RestoreAdminUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RestoreAdminUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RestoreAdminUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (RestoreAdminUser) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// ResumeFederatedAuthorization は操作 ResumeFederatedAuthorization が宣言した状態コードの応答だけを書く。
type ResumeFederatedAuthorization struct{}

func (ResumeFederatedAuthorization) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ResumeFederatedAuthorization) Status302(c *echo.Context, body Body) error {
	return body.writeWith(c, 302)
}

func (ResumeFederatedAuthorization) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (ResumeFederatedAuthorization) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ResumeFederatedAuthorization) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ResumeFederatedAuthorization) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// ResumeProvisioningConnection は操作 ResumeProvisioningConnection が宣言した状態コードの応答だけを書く。
type ResumeProvisioningConnection struct{}

func (ResumeProvisioningConnection) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (ResumeProvisioningConnection) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (ResumeProvisioningConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (ResumeProvisioningConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (ResumeProvisioningConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RetryLifecycleWorkflowRun は操作 RetryLifecycleWorkflowRun が宣言した状態コードの応答だけを書く。
type RetryLifecycleWorkflowRun struct{}

func (RetryLifecycleWorkflowRun) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RetryLifecycleWorkflowRun) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RetryLifecycleWorkflowRun) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RetryLifecycleWorkflowRun) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// RetryProvisioningTask は操作 RetryProvisioningTask が宣言した状態コードの応答だけを書く。
type RetryProvisioningTask struct{}

func (RetryProvisioningTask) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RetryProvisioningTask) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RetryProvisioningTask) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RetryProvisioningTask) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RetryProvisioningTask) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// Revoke は操作 Revoke が宣言した状態コードの応答だけを書く。
type Revoke struct{}

func (Revoke) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (Revoke) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (Revoke) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

// RevokeAdminConsent は操作 RevokeAdminConsent が宣言した状態コードの応答だけを書く。
type RevokeAdminConsent struct{}

func (RevokeAdminConsent) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeAdminConsent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeAdminConsent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RevokeAdminConsent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RevokeApiToken は操作 RevokeApiToken が宣言した状態コードの応答だけを書く。
type RevokeApiToken struct{}

func (RevokeApiToken) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeApiToken) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeApiToken) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// RevokeApplicationClientSecret は操作 RevokeApplicationClientSecret が宣言した状態コードの応答だけを書く。
type RevokeApplicationClientSecret struct{}

func (RevokeApplicationClientSecret) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RevokeApplicationClientSecret) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RevokeApplicationClientSecret) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeApplicationClientSecret) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RevokeApplicationClientSecret) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RevokeMfaEnrollmentBypass は操作 RevokeMfaEnrollmentBypass が宣言した状態コードの応答だけを書く。
type RevokeMfaEnrollmentBypass struct{}

func (RevokeMfaEnrollmentBypass) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeMfaEnrollmentBypass) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeMfaEnrollmentBypass) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// RevokeMyAgentDelegation は操作 RevokeMyAgentDelegation が宣言した状態コードの応答だけを書く。
type RevokeMyAgentDelegation struct{}

func (RevokeMyAgentDelegation) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeMyAgentDelegation) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeMyAgentDelegation) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RevokeMyAgentDelegation) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RevokeMyConsent は操作 RevokeMyConsent が宣言した状態コードの応答だけを書く。
type RevokeMyConsent struct{}

func (RevokeMyConsent) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeMyConsent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeMyConsent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RevokeMyConsent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RevokeMyOtherSessions は操作 RevokeMyOtherSessions が宣言した状態コードの応答だけを書く。
type RevokeMyOtherSessions struct{}

func (RevokeMyOtherSessions) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeMyOtherSessions) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeMyOtherSessions) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// RevokeMySession は操作 RevokeMySession が宣言した状態コードの応答だけを書く。
type RevokeMySession struct{}

func (RevokeMySession) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeMySession) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeMySession) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RevokeMySession) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RevokeMyTrustedDevice は操作 RevokeMyTrustedDevice が宣言した状態コードの応答だけを書く。
type RevokeMyTrustedDevice struct{}

func (RevokeMyTrustedDevice) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeMyTrustedDevice) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeMyTrustedDevice) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RevokeMyTrustedDevice) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RevokeMyTrustedDevices は操作 RevokeMyTrustedDevices が宣言した状態コードの応答だけを書く。
type RevokeMyTrustedDevices struct{}

func (RevokeMyTrustedDevices) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeMyTrustedDevices) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeMyTrustedDevices) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// RevokePersonalApiToken は操作 RevokePersonalApiToken が宣言した状態コードの応答だけを書く。
type RevokePersonalApiToken struct{}

func (RevokePersonalApiToken) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokePersonalApiToken) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokePersonalApiToken) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// RevokeRecoveryCodes は操作 RevokeRecoveryCodes が宣言した状態コードの応答だけを書く。
type RevokeRecoveryCodes struct{}

func (RevokeRecoveryCodes) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeRecoveryCodes) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeRecoveryCodes) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RevokeRecoveryCodes) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// RevokeSession は操作 RevokeSession が宣言した状態コードの応答だけを書く。
type RevokeSession struct{}

func (RevokeSession) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeSession) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeSession) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RevokeSession) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RevokeUserSessions は操作 RevokeUserSessions が宣言した状態コードの応答だけを書く。
type RevokeUserSessions struct{}

func (RevokeUserSessions) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (RevokeUserSessions) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RevokeUserSessions) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// RotateApplicationClientSecret は操作 RotateApplicationClientSecret が宣言した状態コードの応答だけを書く。
type RotateApplicationClientSecret struct{}

func (RotateApplicationClientSecret) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RotateApplicationClientSecret) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RotateApplicationClientSecret) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RotateApplicationClientSecret) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RotateApplicationClientSecret) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RotateApplicationClientSecret) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (RotateApplicationClientSecret) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// RotateTenantDataKey は操作 RotateTenantDataKey が宣言した状態コードの応答だけを書く。
type RotateTenantDataKey struct{}

func (RotateTenantDataKey) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RotateTenantDataKey) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RotateTenantDataKey) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RotateTenantDataKey) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RotateTenantDataKey) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// RotateTenantSigningKey は操作 RotateTenantSigningKey が宣言した状態コードの応答だけを書く。
type RotateTenantSigningKey struct{}

func (RotateTenantSigningKey) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (RotateTenantSigningKey) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (RotateTenantSigningKey) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (RotateTenantSigningKey) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (RotateTenantSigningKey) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (RotateTenantSigningKey) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// SamlSingleLogout は操作 SamlSingleLogout が宣言した状態コードの応答だけを書く。
type SamlSingleLogout struct{}

func (SamlSingleLogout) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SamlSingleLogout) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (SamlSingleLogout) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SamlSingleLogout) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// SamlSingleLogoutDefault は操作 SamlSingleLogoutDefault が宣言した状態コードの応答だけを書く。
type SamlSingleLogoutDefault struct{}

func (SamlSingleLogoutDefault) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SamlSingleLogoutDefault) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (SamlSingleLogoutDefault) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SamlSingleLogoutDefault) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// SamlSingleSignOn は操作 SamlSingleSignOn が宣言した状態コードの応答だけを書く。
type SamlSingleSignOn struct{}

func (SamlSingleSignOn) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SamlSingleSignOn) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (SamlSingleSignOn) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SamlSingleSignOn) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SamlSingleSignOn) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// SamlSingleSignOnDefault は操作 SamlSingleSignOnDefault が宣言した状態コードの応答だけを書く。
type SamlSingleSignOnDefault struct{}

func (SamlSingleSignOnDefault) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SamlSingleSignOnDefault) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (SamlSingleSignOnDefault) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SamlSingleSignOnDefault) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SamlSingleSignOnDefault) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// SendDirectoryGroupBatch は操作 SendDirectoryGroupBatch が宣言した状態コードの応答だけを書く。
type SendDirectoryGroupBatch struct{}

func (SendDirectoryGroupBatch) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SendDirectoryGroupBatch) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SendDirectoryGroupBatch) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SendDirectoryGroupBatch) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (SendDirectoryGroupBatch) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// SendDirectoryUserBatch は操作 SendDirectoryUserBatch が宣言した状態コードの応答だけを書く。
type SendDirectoryUserBatch struct{}

func (SendDirectoryUserBatch) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SendDirectoryUserBatch) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SendDirectoryUserBatch) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SendDirectoryUserBatch) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (SendDirectoryUserBatch) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// SendTestNotification は操作 SendTestNotification が宣言した状態コードの応答だけを書く。
type SendTestNotification struct{}

func (SendTestNotification) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SendTestNotification) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SendTestNotification) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SendTestNotification) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// SetApplicationCategories は操作 SetApplicationCategories が宣言した状態コードの応答だけを書く。
type SetApplicationCategories struct{}

func (SetApplicationCategories) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SetApplicationCategories) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SetApplicationCategories) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SetApplicationCategories) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SetApplicationCategories) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (SetApplicationCategories) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// SetGroupRoleDelegation は操作 SetGroupRoleDelegation が宣言した状態コードの応答だけを書く。
type SetGroupRoleDelegation struct{}

func (SetGroupRoleDelegation) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SetGroupRoleDelegation) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SetGroupRoleDelegation) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SetGroupRoleDelegation) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SetGroupRoleDelegation) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (SetGroupRoleDelegation) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// SetTenantEndpointStyle は操作 SetTenantEndpointStyle が宣言した状態コードの応答だけを書く。
type SetTenantEndpointStyle struct{}

func (SetTenantEndpointStyle) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (SetTenantEndpointStyle) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SetTenantEndpointStyle) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SetTenantEndpointStyle) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SetTenantEndpointStyle) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// SetUserRequiredAction は操作 SetUserRequiredAction が宣言した状態コードの応答だけを書く。
type SetUserRequiredAction struct{}

func (SetUserRequiredAction) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SetUserRequiredAction) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SetUserRequiredAction) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SetUserRequiredAction) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SetUserRequiredAction) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (SetUserRequiredAction) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// StartAdminAuditExport は操作 StartAdminAuditExport が宣言した状態コードの応答だけを書く。
type StartAdminAuditExport struct{}

func (StartAdminAuditExport) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (StartAdminAuditExport) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (StartAdminAuditExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartAdminAuditExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartAdminAuditExport) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

func (StartAdminAuditExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (StartAdminAuditExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// StartBrowserMfaEnrollment は操作 StartBrowserMfaEnrollment が宣言した状態コードの応答だけを書く。
type StartBrowserMfaEnrollment struct{}

func (StartBrowserMfaEnrollment) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (StartBrowserMfaEnrollment) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartBrowserMfaEnrollment) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// StartBrowserWebAuthn は操作 StartBrowserWebAuthn が宣言した状態コードの応答だけを書く。
type StartBrowserWebAuthn struct{}

func (StartBrowserWebAuthn) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (StartBrowserWebAuthn) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartBrowserWebAuthn) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartBrowserWebAuthn) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (StartBrowserWebAuthn) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// StartDirectoryIngestionRun は操作 StartDirectoryIngestionRun が宣言した状態コードの応答だけを書く。
type StartDirectoryIngestionRun struct{}

func (StartDirectoryIngestionRun) Status201(c *echo.Context, body Body) error {
	return body.writeWith(c, 201)
}

func (StartDirectoryIngestionRun) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (StartDirectoryIngestionRun) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartDirectoryIngestionRun) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// StartFederatedLogin は操作 StartFederatedLogin が宣言した状態コードの応答だけを書く。
type StartFederatedLogin struct{}

func (StartFederatedLogin) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (StartFederatedLogin) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (StartFederatedLogin) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// StartFullResync は操作 StartFullResync が宣言した状態コードの応答だけを書く。
type StartFullResync struct{}

func (StartFullResync) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (StartFullResync) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartFullResync) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartFullResync) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (StartFullResync) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// StartGroupCsvExport は操作 StartGroupCsvExport が宣言した状態コードの応答だけを書く。
type StartGroupCsvExport struct{}

func (StartGroupCsvExport) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (StartGroupCsvExport) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (StartGroupCsvExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartGroupCsvExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartGroupCsvExport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (StartGroupCsvExport) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (StartGroupCsvExport) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

func (StartGroupCsvExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (StartGroupCsvExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// StartGroupMemberCsvExport は操作 StartGroupMemberCsvExport が宣言した状態コードの応答だけを書く。
type StartGroupMemberCsvExport struct{}

func (StartGroupMemberCsvExport) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (StartGroupMemberCsvExport) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (StartGroupMemberCsvExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartGroupMemberCsvExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartGroupMemberCsvExport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (StartGroupMemberCsvExport) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (StartGroupMemberCsvExport) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

func (StartGroupMemberCsvExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (StartGroupMemberCsvExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// StartStepUpAuthentication は操作 StartStepUpAuthentication が宣言した状態コードの応答だけを書く。
type StartStepUpAuthentication struct{}

func (StartStepUpAuthentication) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (StartStepUpAuthentication) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartStepUpAuthentication) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// StartStepUpWebAuthnChallenge は操作 StartStepUpWebAuthnChallenge が宣言した状態コードの応答だけを書く。
type StartStepUpWebAuthnChallenge struct{}

func (StartStepUpWebAuthnChallenge) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (StartStepUpWebAuthnChallenge) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartStepUpWebAuthnChallenge) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartStepUpWebAuthnChallenge) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// StartSystemAuditExport は操作 StartSystemAuditExport が宣言した状態コードの応答だけを書く。
type StartSystemAuditExport struct{}

func (StartSystemAuditExport) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (StartSystemAuditExport) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (StartSystemAuditExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartSystemAuditExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartSystemAuditExport) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

func (StartSystemAuditExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (StartSystemAuditExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// StartTotpEnrollment は操作 StartTotpEnrollment が宣言した状態コードの応答だけを書く。
type StartTotpEnrollment struct{}

func (StartTotpEnrollment) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (StartTotpEnrollment) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartTotpEnrollment) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartTotpEnrollment) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// StartupProbe は操作 StartupProbe が宣言した状態コードの応答だけを書く。
type StartupProbe struct{}

func (StartupProbe) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (StartupProbe) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// StartUserCsvExport は操作 StartUserCsvExport が宣言した状態コードの応答だけを書く。
type StartUserCsvExport struct{}

func (StartUserCsvExport) Status202(c *echo.Context, body Body) error {
	return body.writeWith(c, 202)
}

func (StartUserCsvExport) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (StartUserCsvExport) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartUserCsvExport) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartUserCsvExport) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (StartUserCsvExport) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (StartUserCsvExport) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

func (StartUserCsvExport) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

func (StartUserCsvExport) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// StartWebAuthnRegistration は操作 StartWebAuthnRegistration が宣言した状態コードの応答だけを書く。
type StartWebAuthnRegistration struct{}

func (StartWebAuthnRegistration) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (StartWebAuthnRegistration) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (StartWebAuthnRegistration) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (StartWebAuthnRegistration) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// SubmitBrowserConsent は操作 SubmitBrowserConsent が宣言した状態コードの応答だけを書く。
type SubmitBrowserConsent struct{}

func (SubmitBrowserConsent) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SubmitBrowserConsent) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SubmitBrowserConsent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SubmitBrowserConsent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SubmitBrowserConsent) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// SubmitBrowserDevice は操作 SubmitBrowserDevice が宣言した状態コードの応答だけを書く。
type SubmitBrowserDevice struct{}

func (SubmitBrowserDevice) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SubmitBrowserDevice) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SubmitBrowserDevice) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SubmitBrowserDevice) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// SubmitBrowserLogin は操作 SubmitBrowserLogin が宣言した状態コードの応答だけを書く。
type SubmitBrowserLogin struct{}

func (SubmitBrowserLogin) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SubmitBrowserLogin) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SubmitBrowserLogin) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SubmitBrowserLogin) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SubmitBrowserLogin) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (SubmitBrowserLogin) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// SubmitBrowserRecoveryCode は操作 SubmitBrowserRecoveryCode が宣言した状態コードの応答だけを書く。
type SubmitBrowserRecoveryCode struct{}

func (SubmitBrowserRecoveryCode) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SubmitBrowserRecoveryCode) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SubmitBrowserRecoveryCode) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SubmitBrowserRecoveryCode) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SubmitBrowserRecoveryCode) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// SubmitBrowserTotp は操作 SubmitBrowserTotp が宣言した状態コードの応答だけを書く。
type SubmitBrowserTotp struct{}

func (SubmitBrowserTotp) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SubmitBrowserTotp) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SubmitBrowserTotp) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SubmitBrowserTotp) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SubmitBrowserTotp) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// SubmitBrowserWebAuthn は操作 SubmitBrowserWebAuthn が宣言した状態コードの応答だけを書く。
type SubmitBrowserWebAuthn struct{}

func (SubmitBrowserWebAuthn) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (SubmitBrowserWebAuthn) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (SubmitBrowserWebAuthn) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (SubmitBrowserWebAuthn) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (SubmitBrowserWebAuthn) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// TestDirectoryDelegation は操作 TestDirectoryDelegation が宣言した状態コードの応答だけを書く。
type TestDirectoryDelegation struct{}

func (TestDirectoryDelegation) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (TestDirectoryDelegation) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (TestDirectoryDelegation) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (TestDirectoryDelegation) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (TestDirectoryDelegation) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (TestDirectoryDelegation) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (TestDirectoryDelegation) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// TestIdentityProviderConnection は操作 TestIdentityProviderConnection が宣言した状態コードの応答だけを書く。
type TestIdentityProviderConnection struct{}

func (TestIdentityProviderConnection) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (TestIdentityProviderConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (TestIdentityProviderConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (TestIdentityProviderConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// TestProvisioningConnection は操作 TestProvisioningConnection が宣言した状態コードの応答だけを書く。
type TestProvisioningConnection struct{}

func (TestProvisioningConnection) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (TestProvisioningConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (TestProvisioningConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (TestProvisioningConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// Token は操作 Token が宣言した状態コードの応答だけを書く。
type Token struct{}

func (Token) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (Token) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (Token) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (Token) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (Token) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// UnassignApplication は操作 UnassignApplication が宣言した状態コードの応答だけを書く。
type UnassignApplication struct{}

func (UnassignApplication) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (UnassignApplication) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UnassignApplication) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// UnbindAgentCredential は操作 UnbindAgentCredential が宣言した状態コードの応答だけを書く。
type UnbindAgentCredential struct{}

func (UnbindAgentCredential) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (UnbindAgentCredential) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UnbindAgentCredential) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UnbindAgentCredential) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UnlinkExternalIdentity は操作 UnlinkExternalIdentity が宣言した状態コードの応答だけを書く。
type UnlinkExternalIdentity struct{}

func (UnlinkExternalIdentity) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (UnlinkExternalIdentity) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UnlinkExternalIdentity) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// UnlinkMyUpstreamOAuthConnection は操作 UnlinkMyUpstreamOAuthConnection が宣言した状態コードの応答だけを書く。
type UnlinkMyUpstreamOAuthConnection struct{}

func (UnlinkMyUpstreamOAuthConnection) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (UnlinkMyUpstreamOAuthConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UnlinkMyUpstreamOAuthConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UnlinkMyUpstreamOAuthConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UnlinkScimDirectoryUser は操作 UnlinkScimDirectoryUser が宣言した状態コードの応答だけを書く。
type UnlinkScimDirectoryUser struct{}

func (UnlinkScimDirectoryUser) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (UnlinkScimDirectoryUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UnlinkScimDirectoryUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UnlinkScimDirectoryUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UnlinkScimDirectoryUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// UpdateAccessReviewPlan は操作 UpdateAccessReviewPlan が宣言した状態コードの応答だけを書く。
type UpdateAccessReviewPlan struct{}

func (UpdateAccessReviewPlan) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAccessReviewPlan) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAccessReviewPlan) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAccessReviewPlan) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAccessReviewPlan) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// UpdateAdminAgentSignInPolicy は操作 UpdateAdminAgentSignInPolicy が宣言した状態コードの応答だけを書く。
type UpdateAdminAgentSignInPolicy struct{}

func (UpdateAdminAgentSignInPolicy) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAdminAgentSignInPolicy) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAdminAgentSignInPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAdminAgentSignInPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAdminAgentSignInPolicy) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateAdminAgentSignInPolicy) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// UpdateAdminApplication は操作 UpdateAdminApplication が宣言した状態コードの応答だけを書く。
type UpdateAdminApplication struct{}

func (UpdateAdminApplication) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAdminApplication) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAdminApplication) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAdminApplication) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAdminApplication) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateAdminApplication) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// UpdateAdminMcpGateway は操作 UpdateAdminMcpGateway が宣言した状態コードの応答だけを書く。
type UpdateAdminMcpGateway struct{}

func (UpdateAdminMcpGateway) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAdminMcpGateway) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAdminMcpGateway) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAdminMcpGateway) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAdminMcpGateway) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateAdminMcpGateway) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateAdminMcpGateway) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (UpdateAdminMcpGateway) Status503(c *echo.Context, body Body) error {
	return body.writeWith(c, 503)
}

// UpdateAdminMcpResourceServer は操作 UpdateAdminMcpResourceServer が宣言した状態コードの応答だけを書く。
type UpdateAdminMcpResourceServer struct{}

func (UpdateAdminMcpResourceServer) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAdminMcpResourceServer) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAdminMcpResourceServer) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAdminMcpResourceServer) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAdminMcpResourceServer) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateAdminMcpResourceServer) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateAdminMcpResourceServer) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateAdminOAuth2Client は操作 UpdateAdminOAuth2Client が宣言した状態コードの応答だけを書く。
type UpdateAdminOAuth2Client struct{}

func (UpdateAdminOAuth2Client) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAdminOAuth2Client) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAdminOAuth2Client) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAdminOAuth2Client) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAdminOAuth2Client) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateAdminOAuth2Client) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// UpdateAdminSettings は操作 UpdateAdminSettings が宣言した状態コードの応答だけを書く。
type UpdateAdminSettings struct{}

func (UpdateAdminSettings) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAdminSettings) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAdminSettings) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAdminSettings) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAdminSettings) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

func (UpdateAdminSettings) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateAdminUser は操作 UpdateAdminUser が宣言した状態コードの応答だけを書く。
type UpdateAdminUser struct{}

func (UpdateAdminUser) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAdminUser) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAdminUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAdminUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAdminUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateAdminUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateAdminUser) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

func (UpdateAdminUser) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateAgent は操作 UpdateAgent が宣言した状態コードの応答だけを書く。
type UpdateAgent struct{}

func (UpdateAgent) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAgent) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAgent) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAgent) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAgent) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateAgent) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateAgent) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateAgentWorkloadBinding は操作 UpdateAgentWorkloadBinding が宣言した状態コードの応答だけを書く。
type UpdateAgentWorkloadBinding struct{}

func (UpdateAgentWorkloadBinding) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAgentWorkloadBinding) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAgentWorkloadBinding) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAgentWorkloadBinding) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAgentWorkloadBinding) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateAgentWorkloadBinding) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateAgentWorkloadBinding) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateApplicationCategory は操作 UpdateApplicationCategory が宣言した状態コードの応答だけを書く。
type UpdateApplicationCategory struct{}

func (UpdateApplicationCategory) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateApplicationCategory) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateApplicationCategory) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateApplicationCategory) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateApplicationCategory) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateApplicationCategory) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateApplicationOidcConfig は操作 UpdateApplicationOidcConfig が宣言した状態コードの応答だけを書く。
type UpdateApplicationOidcConfig struct{}

func (UpdateApplicationOidcConfig) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (UpdateApplicationOidcConfig) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateApplicationOidcConfig) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateApplicationOidcConfig) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateApplicationOidcConfig) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UpdateApplicationSamlConfig は操作 UpdateApplicationSamlConfig が宣言した状態コードの応答だけを書く。
type UpdateApplicationSamlConfig struct{}

func (UpdateApplicationSamlConfig) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (UpdateApplicationSamlConfig) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateApplicationSamlConfig) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateApplicationSamlConfig) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateApplicationSamlConfig) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UpdateApplicationWsFedConfig は操作 UpdateApplicationWsFedConfig が宣言した状態コードの応答だけを書く。
type UpdateApplicationWsFedConfig struct{}

func (UpdateApplicationWsFedConfig) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (UpdateApplicationWsFedConfig) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateApplicationWsFedConfig) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateApplicationWsFedConfig) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateApplicationWsFedConfig) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateApplicationWsFedConfig) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// UpdateAppSignInPolicy は操作 UpdateAppSignInPolicy が宣言した状態コードの応答だけを書く。
type UpdateAppSignInPolicy struct{}

func (UpdateAppSignInPolicy) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateAppSignInPolicy) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateAppSignInPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateAppSignInPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateAppSignInPolicy) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateAppSignInPolicy) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// UpdateDirectoryConnectorThresholds は操作 UpdateDirectoryConnectorThresholds が宣言した状態コードの応答だけを書く。
type UpdateDirectoryConnectorThresholds struct{}

func (UpdateDirectoryConnectorThresholds) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateDirectoryConnectorThresholds) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateDirectoryConnectorThresholds) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateDirectoryConnectorThresholds) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateDirectoryConnectorThresholds) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UpdateDynamicGroupRule は操作 UpdateDynamicGroupRule が宣言した状態コードの応答だけを書く。
type UpdateDynamicGroupRule struct{}

func (UpdateDynamicGroupRule) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateDynamicGroupRule) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateDynamicGroupRule) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateDynamicGroupRule) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateDynamicGroupRule) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateDynamicGroupRule) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateDynamicGroupRule) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateGroup は操作 UpdateGroup が宣言した状態コードの応答だけを書く。
type UpdateGroup struct{}

func (UpdateGroup) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateGroup) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateGroup) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateGroup) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateGroup) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateGroup) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateGroup) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

func (UpdateGroup) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateIdentityProviderConnection は操作 UpdateIdentityProviderConnection が宣言した状態コードの応答だけを書く。
type UpdateIdentityProviderConnection struct{}

func (UpdateIdentityProviderConnection) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateIdentityProviderConnection) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateIdentityProviderConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateIdentityProviderConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateIdentityProviderConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UpdateLifecycleWorkflow は操作 UpdateLifecycleWorkflow が宣言した状態コードの応答だけを書く。
type UpdateLifecycleWorkflow struct{}

func (UpdateLifecycleWorkflow) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateLifecycleWorkflow) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateLifecycleWorkflow) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateLifecycleWorkflow) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateLifecycleWorkflow) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// UpdateMyNotificationPreferences は操作 UpdateMyNotificationPreferences が宣言した状態コードの応答だけを書く。
type UpdateMyNotificationPreferences struct{}

func (UpdateMyNotificationPreferences) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateMyNotificationPreferences) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateMyNotificationPreferences) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateMyNotificationPreferences) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// UpdateNotificationTemplate は操作 UpdateNotificationTemplate が宣言した状態コードの応答だけを書く。
type UpdateNotificationTemplate struct{}

func (UpdateNotificationTemplate) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateNotificationTemplate) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateNotificationTemplate) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateNotificationTemplate) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateNotificationTemplate) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// UpdateProvisioningConnection は操作 UpdateProvisioningConnection が宣言した状態コードの応答だけを書く。
type UpdateProvisioningConnection struct{}

func (UpdateProvisioningConnection) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateProvisioningConnection) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateProvisioningConnection) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateProvisioningConnection) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateProvisioningConnection) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UpdateRoleDefinition は操作 UpdateRoleDefinition が宣言した状態コードの応答だけを書く。
type UpdateRoleDefinition struct{}

func (UpdateRoleDefinition) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateRoleDefinition) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateRoleDefinition) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateRoleDefinition) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateRoleDefinition) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateRoleDefinition) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateRoleDefinition) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateSamlIdentityProviderProfile は操作 UpdateSamlIdentityProviderProfile が宣言した状態コードの応答だけを書く。
type UpdateSamlIdentityProviderProfile struct{}

func (UpdateSamlIdentityProviderProfile) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateSamlIdentityProviderProfile) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateSamlIdentityProviderProfile) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateSamlIdentityProviderProfile) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateSamlIdentityProviderProfile) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateSamlIdentityProviderProfile) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// UpdateScimGroup は操作 UpdateScimGroup が宣言した状態コードの応答だけを書く。
type UpdateScimGroup struct{}

func (UpdateScimGroup) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateScimGroup) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateScimGroup) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateScimGroup) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateScimGroup) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateScimGroup) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// UpdateScimUser は操作 UpdateScimUser が宣言した状態コードの応答だけを書く。
type UpdateScimUser struct{}

func (UpdateScimUser) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateScimUser) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateScimUser) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateScimUser) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateScimUser) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateScimUser) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// UpdateSsfStream は操作 UpdateSsfStream が宣言した状態コードの応答だけを書く。
type UpdateSsfStream struct{}

func (UpdateSsfStream) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateSsfStream) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateSsfStream) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateSsfStream) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateSsfStream) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateSsfStream) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateSsfStreamConfiguration は操作 UpdateSsfStreamConfiguration が宣言した状態コードの応答だけを書く。
type UpdateSsfStreamConfiguration struct{}

func (UpdateSsfStreamConfiguration) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateSsfStreamConfiguration) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateSsfStreamConfiguration) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateSsfStreamConfiguration) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateSsfStreamConfiguration) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UpdateSsfStreamStatus は操作 UpdateSsfStreamStatus が宣言した状態コードの応答だけを書く。
type UpdateSsfStreamStatus struct{}

func (UpdateSsfStreamStatus) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateSsfStreamStatus) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateSsfStreamStatus) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateSsfStreamStatus) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateSsfStreamStatus) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UpdateTenant は操作 UpdateTenant が宣言した状態コードの応答だけを書く。
type UpdateTenant struct{}

func (UpdateTenant) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateTenant) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateTenant) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateTenant) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateTenant) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateTenant) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateTenantBranding は操作 UpdateTenantBranding が宣言した状態コードの応答だけを書く。
type UpdateTenantBranding struct{}

func (UpdateTenantBranding) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateTenantBranding) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateTenantBranding) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateTenantBranding) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateTenantBranding) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// UpdateTenantDefaultSignInPolicy は操作 UpdateTenantDefaultSignInPolicy が宣言した状態コードの応答だけを書く。
type UpdateTenantDefaultSignInPolicy struct{}

func (UpdateTenantDefaultSignInPolicy) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateTenantDefaultSignInPolicy) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateTenantDefaultSignInPolicy) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateTenantDefaultSignInPolicy) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateTenantDefaultSignInPolicy) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

// UpdateTenantGroupAttributeSchema は操作 UpdateTenantGroupAttributeSchema が宣言した状態コードの応答だけを書く。
type UpdateTenantGroupAttributeSchema struct{}

func (UpdateTenantGroupAttributeSchema) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateTenantGroupAttributeSchema) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateTenantGroupAttributeSchema) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateTenantGroupAttributeSchema) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateTenantGroupAttributeSchema) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

func (UpdateTenantGroupAttributeSchema) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateTenantQuota は操作 UpdateTenantQuota が宣言した状態コードの応答だけを書く。
type UpdateTenantQuota struct{}

func (UpdateTenantQuota) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateTenantQuota) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateTenantQuota) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateTenantQuota) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateTenantQuota) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateTenantQuota) Status500(c *echo.Context, body Body) error {
	return body.writeWith(c, 500)
}

// UpdateTenantUserAttributeSchema は操作 UpdateTenantUserAttributeSchema が宣言した状態コードの応答だけを書く。
type UpdateTenantUserAttributeSchema struct{}

func (UpdateTenantUserAttributeSchema) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateTenantUserAttributeSchema) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateTenantUserAttributeSchema) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateTenantUserAttributeSchema) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateTenantUserAttributeSchema) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateTenantUserAttributeSchema) Status412(c *echo.Context, body Body) error {
	return body.writeWith(c, 412)
}

func (UpdateTenantUserAttributeSchema) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateUpstreamOAuthConnector は操作 UpdateUpstreamOAuthConnector が宣言した状態コードの応答だけを書く。
type UpdateUpstreamOAuthConnector struct{}

func (UpdateUpstreamOAuthConnector) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateUpstreamOAuthConnector) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateUpstreamOAuthConnector) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateUpstreamOAuthConnector) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateUpstreamOAuthConnector) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateUpstreamOAuthConnector) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

// UpdateUserProfile は操作 UpdateUserProfile が宣言した状態コードの応答だけを書く。
type UpdateUserProfile struct{}

func (UpdateUserProfile) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateUserProfile) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateUserProfile) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateUserProfile) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateUserProfile) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateUserProfile) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateUserProfile) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UpdateWagProvider は操作 UpdateWagProvider が宣言した状態コードの応答だけを書く。
type UpdateWagProvider struct{}

func (UpdateWagProvider) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateWagProvider) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateWagProvider) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateWagProvider) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateWagProvider) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UpdateWorkloadTrustBundle は操作 UpdateWorkloadTrustBundle が宣言した状態コードの応答だけを書く。
type UpdateWorkloadTrustBundle struct{}

func (UpdateWorkloadTrustBundle) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UpdateWorkloadTrustBundle) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UpdateWorkloadTrustBundle) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UpdateWorkloadTrustBundle) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UpdateWorkloadTrustBundle) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (UpdateWorkloadTrustBundle) Status409(c *echo.Context, body Body) error {
	return body.writeWith(c, 409)
}

func (UpdateWorkloadTrustBundle) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// UploadApplicationIcon は操作 UploadApplicationIcon が宣言した状態コードの応答だけを書く。
type UploadApplicationIcon struct{}

func (UploadApplicationIcon) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UploadApplicationIcon) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UploadApplicationIcon) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UploadApplicationIcon) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UploadApplicationIcon) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

// UploadTenantBrandingAsset は操作 UploadTenantBrandingAsset が宣言した状態コードの応答だけを書く。
type UploadTenantBrandingAsset struct{}

func (UploadTenantBrandingAsset) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UploadTenantBrandingAsset) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UploadTenantBrandingAsset) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UploadTenantBrandingAsset) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// UserInfo は操作 UserInfo が宣言した状態コードの応答だけを書く。
type UserInfo struct{}

func (UserInfo) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (UserInfo) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (UserInfo) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (UserInfo) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (UserInfo) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// VerifySsfStream は操作 VerifySsfStream が宣言した状態コードの応答だけを書く。
type VerifySsfStream struct{}

func (VerifySsfStream) Status204(c *echo.Context, body Body) error {
	return body.writeWith(c, 204)
}

func (VerifySsfStream) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (VerifySsfStream) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (VerifySsfStream) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (VerifySsfStream) Status404(c *echo.Context, body Body) error {
	return body.writeWith(c, 404)
}

func (VerifySsfStream) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// WriteMcpAssignments は操作 WriteMcpAssignments が宣言した状態コードの応答だけを書く。
type WriteMcpAssignments struct{}

func (WriteMcpAssignments) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (WriteMcpAssignments) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (WriteMcpAssignments) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (WriteMcpAssignments) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (WriteMcpAssignments) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

// WsFederationSignIn は操作 WsFederationSignIn が宣言した状態コードの応答だけを書く。
type WsFederationSignIn struct{}

func (WsFederationSignIn) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (WsFederationSignIn) Status303(c *echo.Context, body Body) error {
	return body.writeWith(c, 303)
}

func (WsFederationSignIn) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (WsFederationSignIn) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (WsFederationSignIn) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

func (WsFederationSignIn) Status422(c *echo.Context, body Body) error {
	return body.writeWith(c, 422)
}

func (WsFederationSignIn) Status429(c *echo.Context, body Body) error {
	return body.writeWith(c, 429)
}

// WsTrustIssue は操作 WsTrustIssue が宣言した状態コードの応答だけを書く。
type WsTrustIssue struct{}

func (WsTrustIssue) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}

func (WsTrustIssue) Status400(c *echo.Context, body Body) error {
	return body.writeWith(c, 400)
}

func (WsTrustIssue) Status401(c *echo.Context, body Body) error {
	return body.writeWith(c, 401)
}

func (WsTrustIssue) Status403(c *echo.Context, body Body) error {
	return body.writeWith(c, 403)
}

// WsTrustMetadataExchange は操作 WsTrustMetadataExchange が宣言した状態コードの応答だけを書く。
type WsTrustMetadataExchange struct{}

func (WsTrustMetadataExchange) Status200(c *echo.Context, body Body) error {
	return body.writeWith(c, 200)
}
