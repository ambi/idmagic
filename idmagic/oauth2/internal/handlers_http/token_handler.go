// /token (5 grant types) + /revoke + /introspect
package handlers_http

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	approvalusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/usecases"
	deviceusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/device/usecases"
	policytenancy "github.com/ambi/idmagic/idmagic/oauth2/internal/policy_tenancy"
	tokenusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/token/usecases"
	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
)

// handleToken dispatches by grant_type and records the token issuance golden
// signal (oauth2_token_issuance_total/_duration_seconds{grant_type,outcome})
// exactly once per call, regardless of which branch or error path the grant
// dispatch takes, by observing the final response status after dispatchToken
// returns rather than instrumenting every return statement individually.
// キャッシュの指示はルートの forbidCaching が付ける。
func (d Deps) handleToken(c *echo.Context) error {
	grantType := c.Request().PostFormValue("grant_type")
	start := time.Now()
	ctx, span := tracing.StartOperation(c.Request().Context(), "oauth2.issue_token")
	c.SetRequest(c.Request().WithContext(ctx))
	err := d.dispatchToken(c)
	span.End(err)
	if d.Metrics != nil {
		outcome := "error"
		if response, ok := c.Response().(*echo.Response); ok && response.Status >= 200 && response.Status < 300 {
			outcome = "success"
		}
		if grantType == "" {
			grantType = "unknown"
		}
		d.Metrics.RecordTokenIssuance(grantType, outcome, time.Since(start))
	}
	return err
}

// prepareTokenIssuance は公開 token と内部の交換に同じ発行前の条件を適用する。
// 発行器は値のコピーに載せ、別の要求へ Agent やガードレールを持ち越さない。
func (d Deps) prepareTokenIssuance(ctx context.Context, client *oauthdomain.OAuth2Client, grantType string) (Deps, *agentdomain.Agent, error) {
	if err := tokenusecases.RejectAgentClientWithoutKeyProof(ctx, tokenusecases.AgentIssuanceDeps{AgentRepo: d.AgentRepo, Emit: d.Emit}, client, grantType, clock.Now()); err != nil {
		return d, nil, err
	}
	agent, err := tokenusecases.ResolveIssuableAgent(ctx, tokenusecases.AgentIssuanceDeps{AgentRepo: d.AgentRepo, UserRepo: d.UserRepo, GroupRepo: d.GroupRepo}, client.ClientID)
	if err != nil {
		if refusal := oauthusecases.RejectUnknownAgentKind(ctx, d.Emit, err, client.ClientID, grantType, clock.Now()); refusal != nil {
			return d, nil, refusal
		}
		return d, nil, err
	}
	var requestingAgentID string
	if agent != nil {
		requestingAgentID = agent.ID
	}
	d.TokenIssuer = tokenusecases.IssuerWithAgentGuardrail(tokenusecases.IssuerForRequestingAgent(d.TokenIssuer, requestingAgentID), tokenusecases.AgentGuardrailDeps{
		Policies: d.AgentGuardrailPolicies, Limiter: d.RateLimiter, AgentRepo: d.AgentRepo, UserRepo: d.UserRepo, GroupRepo: d.GroupRepo, Emit: d.Emit,
		ClientID: client.ClientID, GrantType: grantType, RequestID: logging.RequestIDFromContext(ctx),
		RequestingAgentID: requestingAgentID, Now: clock.Now(),
	})
	d.Emit = tokenusecases.EmitForRequestingAgent(d.Emit, requestingAgentID)
	if !slices.Contains(client.GrantTypes, spec.GrantType(grantType)) {
		return d, nil, tokenusecases.NewOAuthError("unauthorized_client", "undeclared grant_type")
	}
	return d, agent, nil
}

// scopeNarrower は、要求したクライアントの Agent を行為者に含めてスコープを割当に絞る部品を返す (REQ-OAUTH2-124)。
func (d Deps) scopeNarrower(requestingAgentID string) oauthusecases.ScopeNarrower {
	return oauthusecases.ScopeNarrower{Servers: d.McpResourceServerRepo, Relations: d.RelationChecker, RequestingAgentID: requestingAgentID, Applications: d.ApplicationUse}
}

func (d Deps) tokenExchangeDeps(requestingAgentID string) tokenusecases.ExchangeTokenDeps {
	return tokenusecases.ExchangeTokenDeps{
		Narrower:   d.scopeNarrower(requestingAgentID),
		ClientRepo: d.ClientRepo, Introspector: tokenusecases.RevocationCheckingIntrospector{Deps: d.introspectDeps()},
		TokenIssuer: d.TokenIssuer, Authorizer: d.Authorizer,
		AuthzDetailTypeRepo: d.AuthzDetailTypeRepo, McpResourceServerRepo: d.McpResourceServerRepo,
		AgentRepo: d.AgentRepo, Consents: d.ConsentRepo, WorkloadVerifier: d.WorkloadVerifier, Emit: d.Emit,
		DelegationPolicy: policytenancy.DelegationPolicyResolver{Tenants: d.TenantRepo},
	}
}

func (d Deps) dispatchToken(c *echo.Context) error {
	if err := c.Request().ParseForm(); err != nil {
		return c.JSON(http.StatusBadRequest, support.OAuthErrorBody("invalid_request", "form parse"))
	}
	if c.Request().PostFormValue("grant_type") == string(spec.GrantJWTBearer) && tokens_jose.IsWAGAssertion(c.Request().PostFormValue("assertion")) {
		return d.handleWAG(c)
	}
	clientStub, err := d.authenticateTokenClient(c)
	if err != nil {
		return writeOAuthError(c, err)
	}
	clientIP := c.RealIP()
	if blocked, err := support.CheckRateLimit(c, d.RateLimiter, d.Metrics, "token", clientStub.ID+"|"+clientIP); err != nil {
		return err
	} else if blocked {
		return nil
	}
	grantType := c.Request().PostFormValue("grant_type")
	if grantType == "" {
		return writeOAuthError(c, tokenusecases.NewOAuthError("invalid_request", "grant_type is required"))
	}
	if !spec.GrantType(grantType).Valid() {
		return writeOAuthError(c, tokenusecases.NewOAuthError("unsupported_grant_type", "Unsupported grant_type: "+grantType))
	}
	client, err := d.ClientRepo.FindByID(c.Request().Context(), support.RequestTenantID(c), clientStub.ID)
	if err != nil {
		return writeOAuthError(c, err)
	}
	if client == nil {
		return writeOAuthError(c, tokenusecases.NewOAuthError("invalid_client", "unknown client_id"))
	}
	if grantType == string(spec.GrantTokenExchange) {
		if c.Request().PostFormValue("token_exchange_grant") != "" {
			return writeOAuthError(c, tokenusecases.NewOAuthError("invalid_request", "token_exchange_grant is no longer supported"))
		}
		// MCP サーバーに設定したクライアントは、その交換先への交換に限り、グラントを宣言したものとして扱う。
		client, err = tokenusecases.McpExchangeClient(c.Request().Context(), d.McpResourceServerRepo, support.RequestTenantID(c),
			client, c.Request().PostForm["resource"])
		if err != nil {
			return writeOAuthError(c, err)
		}
	}
	d, agent, err := d.prepareTokenIssuance(c.Request().Context(), client, grantType)
	if err != nil {
		return writeOAuthError(c, err)
	}
	var requestingAgentID string
	if agent != nil {
		requestingAgentID = agent.ID
	}
	if grantType == "client_credentials" && slices.ContainsFunc(strings.Fields(c.Request().PostFormValue("scope")), spec.IsAccountScope) {
		return writeOAuthError(c, tokenusecases.NewOAuthError("invalid_scope", "account scope requires user subject"))
	}

	// DPoP 検証 (任意)
	var dpopJKT string
	if proof := c.Request().Header.Get("DPoP"); proof != "" && d.DpopReplayStore != nil {
		htu := support.RequestHTU(c, d.Issuer)
		// No ath is required here: the access token it would bind to does not exist
		// at token request time (RFC 9449 §4.3).
		r, err := tokens_jose.VerifyDPoPForToken(c.Request().Context(), proof, "POST", htu, d.DpopReplayStore, clock.Now())
		if err != nil {
			return writeOAuthError(c, tokenusecases.NewOAuthError("invalid_dpop_proof", err.Error()))
		}
		if r != nil {
			dpopJKT = r.JKT
		}
	}

	// 送信者制約の判定はグラント種別の分岐より前に 1 度だけ置く。分岐の後に置くと、
	// グラントを足すたびに同じ判断を書き写すことになり、書き忘れた経路だけ制約が
	// 消える (FAPI2-SENDER-CONSTRAINT)。
	if !client.SenderConstraintSatisfied(dpopJKT, clientStub.MTLSThumbprintS256) {
		return writeOAuthError(c, tokenusecases.NewOAuthError(
			"invalid_request", "this client requires a DPoP proof or a mutual-TLS certificate"))
	}

	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	now := clock.Now()

	switch grantType {
	case "authorization_code":
		out, err := tokenusecases.ExchangeCodeForToken(ctx, tokenusecases.ExchangeCodeDeps{
			ClientRepo: d.ClientRepo, UserRepo: d.UserRepo,
			RequestStore: d.RequestStore, CodeStore: d.CodeStore,
			RefreshStore: d.RefreshStore, AccessTokenDenylist: d.AccessTokenDenylist,
			TokenIssuer: d.TokenIssuer, ClientSessionStore: d.ClientSessionStore,
			McpResourceServerRepo: d.McpResourceServerRepo, Narrower: d.scopeNarrower(requestingAgentID),
			Emit: d.Emit, ResolveAttributeDefs: d.effectiveUserAttributeDefs,
		}, tokenusecases.ExchangeCodeInput{
			ClientID: clientStub.ID, Code: c.Request().PostFormValue("code"),
			CodeVerifier: c.Request().PostFormValue("code_verifier"),
			RedirectURI:  c.Request().PostFormValue("redirect_uri"),
			DpopJKT:      dpopJKT,
			MTLSX5TS256:  clientStub.MTLSThumbprintS256,
			Resource:     c.Request().PostForm["resource"],
		})
		if err != nil {
			return writeOAuthError(c, err)
		}
		body := map[string]any{
			"access_token": out.AccessToken,
			"token_type":   out.TokenType, "expires_in": out.ExpiresIn, "scope": out.Scope,
		}
		if out.IDToken != "" {
			body["id_token"] = out.IDToken
		}
		if out.RefreshToken != "" {
			body["refresh_token"] = out.RefreshToken
		}
		return c.JSON(http.StatusOK, body)

	case "refresh_token":
		rt := c.Request().PostFormValue("refresh_token")
		if rt == "" {
			return writeOAuthError(c, tokenusecases.NewOAuthError("invalid_request", "refresh_token is required"))
		}
		res, err := tokenusecases.RefreshTokens(ctx, tokenusecases.RefreshDeps{
			ClientRepo: d.ClientRepo, UserRepo: d.UserRepo,
			RefreshStore: d.RefreshStore, UserEpochs: d.UserRevocationEpochRepo, TokenIssuer: d.TokenIssuer,
			Applications: d.ApplicationUse, Delegation: d.Delegation,
			Authorizer: d.Authorizer, Emit: d.Emit,
			McpResourceServerRepo: d.McpResourceServerRepo, Narrower: d.scopeNarrower(requestingAgentID),
		}, tokenusecases.RefreshInput{
			ClientID: clientStub.ID, RefreshToken: rt,
			Scope: c.Request().PostFormValue("scope"), Resource: c.Request().PostForm["resource"],
			ProofJKT: dpopJKT, ProofX5TS256: clientStub.MTLSThumbprintS256,
		}, now)
		if err != nil {
			return writeOAuthError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{
			"access_token": res.AccessToken, "refresh_token": res.RefreshToken,
			"token_type": res.TokenType, "expires_in": res.ExpiresIn, "scope": res.Scope,
		})

	case "client_credentials":
		if client.ClientType != spec.ClientConfidential {
			return writeOAuthError(c, tokenusecases.NewOAuthError("unauthorized_client", "public client not allowed"))
		}
		// RFC 8707 resource indicator — 指定時は登録済み Active な
		// McpResourceServer に audience を限定する。未指定時は従来どおり client_id。
		mcpResourceServer, err := tokenusecases.ResolveResourceIndicator(ctx, d.McpResourceServerRepo, support.RequestTenantID(c), c.Request().PostForm["resource"], nil)
		if err != nil {
			return writeOAuthError(c, err)
		}
		scopes := strings.Fields(c.Request().PostFormValue("scope"))
		if len(scopes) == 0 {
			scopes = strings.Fields(client.Scope)
			if mcpResourceServer != nil {
				scopes = mcpResourceServer.DefaultScopesFor(*client)
			}
		}
		// 接続先のスコープは登録の外でも要求でき、割当で絞る (REQ-OAUTH2-124)。
		if oauthusecases.ExceedsClientScopes(client, mcpResourceServer != nil, scopes) {
			return writeOAuthError(c, tokenusecases.NewOAuthError("invalid_scope", "The requested scope is not declared."))
		}
		var audiences []string
		if mcpResourceServer != nil {
			audiences = []string{mcpResourceServer.Resource}
		}
		var sc *oauthdomain.SenderConstraint
		if dpopJKT != "" {
			sc = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintDPoP, JKT: dpopJKT}
		} else if clientStub.MTLSThumbprintS256 != "" {
			sc = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintMTLS, X5TS256: clientStub.MTLSThumbprintS256}
		}
		constraint, bindingErr := oauthusecases.ResourceAccessTokenConstraint(mcpResourceServer, client, sc)
		if bindingErr != nil {
			return writeOAuthError(c, bindingErr)
		}
		sc = constraint
		// client_credentials は人間の承認を記録しないため、Autonomous と確認できた
		// Agent だけが通る (REQ-OAUTH2-050)。
		if err := tokenusecases.RejectAgentIssuanceWithoutApproval(ctx, d.Emit, agent, client.ClientID, grantType, now); err != nil {
			return writeOAuthError(c, err)
		}
		if mcpResourceServer != nil && slices.ContainsFunc(scopes, func(value string) bool { return !mcpResourceServer.AllowsScope(value) }) {
			return writeOAuthError(c, tokenusecases.NewOAuthError("invalid_scope", "request exceeds allowed scope of the resource"))
		}
		input := oauthports.AccessTokenInput{
			Client: client, Sub: client.ClientID, Scopes: scopes,
			SenderConstraint: sc, AuthTime: now.Unix(), AgentID: requestingAgentID,
			Workload:           clientStub.Workload,
			Audiences:          audiences,
			MaxLifetimeSeconds: mcpResourceServer.TokenLifetimeSeconds(),
		}
		if err := d.scopeNarrower(requestingAgentID).NarrowIssuance(ctx, &input, "invalid_scope"); err != nil {
			return writeOAuthError(c, err)
		}
		scopes = input.Scopes
		token, jti, err := d.TokenIssuer.SignAccessToken(ctx, input)
		if err != nil {
			return writeOAuthError(c, err)
		}
		if d.Emit != nil {
			tag := "none"
			if sc != nil {
				tag = string(sc.Type)
			}
			// 利用者が関わらない発行なので userId は空にする。client_id を入れると利用者の操作に見える。
			d.Emit(&oauthdomain.AccessTokenIssued{At: now, TenantID: support.RequestTenantID(c), JTI: jti, ClientID: client.ClientID, Scopes: scopes, SenderConstraint: tag, AgentID: requestingAgentID})
			if mcpResourceServer != nil {
				d.Emit(&oauthdomain.ResourceScopedTokenIssued{At: now, TenantID: support.RequestTenantID(c), ClientID: client.ClientID, Resource: mcpResourceServer.Resource, Scopes: scopes})
			}
		}
		tokenType := oauthdomain.PresentationTokenType(sc)
		return c.JSON(http.StatusOK, map[string]any{
			"access_token": token, "token_type": tokenType,
			"expires_in": input.LifetimeSeconds(d.TokenIssuer.AccessTokenTTLSeconds()), "scope": strings.Join(scopes, " "),
		})

	case "urn:ietf:params:oauth:grant-type:device_code":
		dc := c.Request().PostFormValue("device_code")
		if dc == "" {
			return writeOAuthError(c, tokenusecases.NewOAuthError("invalid_request", "device_code is required"))
		}
		res, err := deviceusecases.ExchangeDeviceCode(ctx, deviceusecases.ExchangeDeviceCodeDeps{
			ClientRepo: d.ClientRepo, UserRepo: d.UserRepo,
			DeviceCodeStore: d.DeviceCodeStore, RefreshStore: d.RefreshStore,
			TokenIssuer:           d.TokenIssuer,
			McpResourceServerRepo: d.McpResourceServerRepo, Delegation: d.Delegation,
			Narrower:             d.scopeNarrower(requestingAgentID),
			Emit:                 d.Emit,
			ResolveAttributeDefs: d.effectiveUserAttributeDefs,
		}, deviceusecases.ExchangeDeviceCodeInput{
			ClientID: clientStub.ID, DeviceCode: dc,
			ProofJKT: dpopJKT, ProofX5TS256: clientStub.MTLSThumbprintS256,
			Resource: c.Request().PostForm["resource"],
		}, now)
		if err != nil {
			return writeOAuthError(c, err)
		}
		body := map[string]any{
			"access_token": res.AccessToken, "token_type": res.TokenType,
			"expires_in": res.ExpiresIn, "scope": res.Scope,
		}
		if res.RefreshToken != "" {
			body["refresh_token"] = res.RefreshToken
		}
		if res.IDToken != "" {
			body["id_token"] = res.IDToken
		}
		return c.JSON(http.StatusOK, body)

	case "urn:openid:params:grant-type:ciba":
		result, err := approvalusecases.ExchangeApproval(ctx, approvalusecases.ExchangeApprovalDeps{
			ClientRepo: d.ClientRepo, UserRepo: d.UserRepo, GroupRepo: d.GroupRepo, AgentRepo: d.AgentRepo,
			Store: d.ApprovalRequestStore, TokenIssuer: d.TokenIssuer,
			ResolveAttributeDefs: d.effectiveUserAttributeDefs, ResourceServers: d.McpResourceServerRepo, Emit: d.Emit,
			Narrower: d.scopeNarrower(requestingAgentID),
		}, approvalusecases.ExchangeApprovalInput{
			ClientID: clientStub.ID, AuthReqID: c.Request().PostFormValue("auth_req_id"),
			ProofJKT: dpopJKT, ProofX5TS256: clientStub.MTLSThumbprintS256,
		}, now)
		if err != nil {
			return writeOAuthError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{
			"access_token": result.AccessToken, "id_token": result.IDToken,
			"token_type": result.TokenType, "expires_in": result.ExpiresIn, "scope": result.Scope,
		})

	case string(spec.GrantJWTBearer), string(spec.GrantJWTDPoP):
		if d.CrossAppAccessPolicies == nil || d.IDJAGReplayStore == nil {
			return writeOAuthError(c, tokenusecases.NewOAuthError("unsupported_grant_type", "Unsupported grant_type: "+grantType))
		}
		return d.redeemIDJAG(c, clientStub, grantType, dpopJKT, requestingAgentID)

	case "urn:ietf:params:oauth:grant-type:token-exchange":
		if c.Request().PostFormValue("requested_token_type") == tokenusecases.TokenTypeIDJAGURN {
			if d.CrossAppAccessPolicies == nil || d.IDJAGSigner == nil || d.IDTokenAssertionVerifier == nil {
				return writeOAuthError(c, tokenusecases.NewOAuthError("invalid_request", "unsupported requested_token_type"))
			}
			return d.issueIDJAG(c, clientStub, dpopJKT)
		}
		exchangeDetails, err := tokenusecases.ParseAuthorizationDetails(c.Request().PostFormValue("authorization_details"))
		if err != nil {
			return writeOAuthError(c, err)
		}
		res, err := tokenusecases.ExchangeToken(ctx, d.tokenExchangeDeps(requestingAgentID), tokenusecases.ExchangeTokenInput{
			ClientID:             clientStub.ID,
			SubjectToken:         c.Request().PostFormValue("subject_token"),
			SubjectTokenType:     c.Request().PostFormValue("subject_token_type"),
			ActorToken:           c.Request().PostFormValue("actor_token"),
			ActorTokenType:       c.Request().PostFormValue("actor_token_type"),
			Resource:             c.Request().PostForm["resource"],
			Audience:             c.Request().PostForm["audience"],
			Scope:                c.Request().PostFormValue("scope"),
			RequestedTokenType:   c.Request().PostFormValue("requested_token_type"),
			ProofJKT:             dpopJKT,
			ProofX5TS256:         clientStub.MTLSThumbprintS256,
			AuthorizationDetails: exchangeDetails,
		}, now)
		if err != nil {
			return writeOAuthError(c, err)
		}
		body := map[string]any{
			"access_token":      res.AccessToken,
			"issued_token_type": res.IssuedTokenType,
			"token_type":        res.TokenType,
			"expires_in":        res.ExpiresIn,
			"scope":             res.Scope,
		}
		if len(res.AuthorizationDetails) > 0 {
			body["authorization_details"] = res.AuthorizationDetails
		}
		return c.JSON(http.StatusOK, body)
	}
	return writeOAuthError(c, tokenusecases.NewOAuthError("unsupported_grant_type", "Unsupported grant_type: "+grantType))
}

func (d Deps) handleRevoke(c *echo.Context) error {
	if err := c.Request().ParseForm(); err != nil {
		return c.JSON(http.StatusBadRequest, support.OAuthErrorBody("invalid_request", "form parse"))
	}
	client := authedClient{}
	var err error
	if builtinID := d.BuiltinResource.RevocationClientID; builtinID != "" &&
		c.Request().PostFormValue("client_id") == builtinID &&
		c.Request().Header.Get("Authorization") == "" && c.Request().PostFormValue("client_secret") == "" {
		client.ID = builtinID
	} else {
		client, err = d.authenticateTokenClient(c)
		if err != nil {
			return writeOAuthError(c, err)
		}
	}
	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	if err := tokenusecases.RevokeToken(ctx, tokenusecases.RevokeDeps{
		RefreshStore: d.RefreshStore, Introspector: d.TokenIntrospector,
		AccessTokenDenylist: d.AccessTokenDenylist, Emit: d.Emit,
		ManagedTokenRevoker: d.ManagedTokenRevoker,
	}, client.ID, c.Request().PostFormValue("token"), clock.Now()); err != nil {
		return writeOAuthError(c, err)
	}
	return c.NoContent(http.StatusOK)
}

// introspectDeps は /introspect とトークン交換の入力の検証が共有する失効判定の依存である。
func (d Deps) introspectDeps() tokenusecases.IntrospectDeps {
	return tokenusecases.IntrospectDeps{
		Introspector: d.TokenIntrospector, RefreshStore: d.RefreshStore,
		AccessTokenDenylist: d.AccessTokenDenylist,
		AgentRepo:           d.AgentRepo, RevocationEpochRepo: d.RevocationEpochRepo,
		Consents: d.ConsentRepo, Clients: d.ClientRepo,
		Users: d.UserRepo, UserEpochs: d.UserRevocationEpochRepo,
		WAG: d.WAGTrust, Applications: d.ApplicationUse, Delegation: d.Delegation,
	}
}

func (d Deps) handleIntrospect(c *echo.Context) error {
	if err := c.Request().ParseForm(); err != nil {
		return c.JSON(http.StatusBadRequest, support.OAuthErrorBody("invalid_request", "form parse"))
	}
	clientStub, err := d.authenticateTokenClient(c)
	if err != nil {
		return writeOAuthError(c, err)
	}
	resp, err := tokenusecases.IntrospectToken(c.Request().Context(), d.introspectDeps(), tokenusecases.IntrospectInput{
		Token:         c.Request().PostFormValue("token"),
		TokenTypeHint: c.Request().PostFormValue("token_type_hint"),
	}, clock.Now())
	if err != nil {
		return writeOAuthError(c, err)
	}
	if resp.FromWAG {
		allowed, err := d.canIntrospectWAG(c, clientStub.ID, resp.Aud)
		if err != nil {
			return writeOAuthError(c, err)
		}
		if !allowed {
			resp = &tokenusecases.IntrospectionResponse{Active: false}
		}
	}
	if d.Emit != nil {
		d.Emit(&oauthdomain.TokenIntrospected{At: clock.Now(), TenantID: support.RequestTenantID(c), RSClientID: clientStub.ID, TokenID: resp.JTI, Active: resp.Active})
	}
	return c.JSON(http.StatusOK, resp)
}
