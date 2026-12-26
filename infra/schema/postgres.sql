CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE tenants (
    id UUID PRIMARY KEY,
    realm TEXT NOT NULL,
    display_name TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'disabled')),
    default_locale TEXT,
    endpoint_style TEXT NOT NULL DEFAULT 'path'
        CHECK (endpoint_style IN ('path', 'subdomain')),
    password_policy_override JSONB,
    password_policy_updated_at TIMESTAMPTZ,
    max_delegation_depth INTEGER,
    trusted_device_max_age_seconds INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    disabled_at TIMESTAMPTZ,
    CONSTRAINT tenants_realm_unique UNIQUE (realm),
    CONSTRAINT tenants_max_delegation_depth_positive
        CHECK (max_delegation_depth IS NULL OR max_delegation_depth >= 1),
    CONSTRAINT tenants_trusted_device_max_age_range
        CHECK (trusted_device_max_age_seconds IS NULL
            OR (trusted_device_max_age_seconds >= 0 AND trusted_device_max_age_seconds <= 7776000)),
    CONSTRAINT tenants_display_name_length CHECK (char_length(display_name) BETWEEN 1 AND 200),
    CONSTRAINT tenants_default_locale_format CHECK (default_locale IS NULL OR default_locale ~ '^[a-z]{2}$'),
    CONSTRAINT tenants_realm_format CHECK (
        realm <> 'admin' AND realm ~ '^[a-z0-9][a-z0-9-]{0,62}$'
    )
);

CREATE TABLE http_idempotency_records (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    principal_id TEXT NOT NULL,
    key_hash TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    response_key_version INTEGER NOT NULL DEFAULT 0,
    response_ciphertext BYTEA,
    CONSTRAINT http_idempotency_key_unique UNIQUE (tenant_id, principal_id, key_hash),
    CONSTRAINT http_idempotency_response_valid CHECK (
        (response_key_version = 0 AND response_ciphertext IS NULL) OR
        (response_key_version > 0 AND response_ciphertext IS NOT NULL)
    )
);
CREATE INDEX http_idempotency_expiry_idx ON http_idempotency_records (expires_at);

CREATE TABLE tenant_quotas (
    tenant_id UUID PRIMARY KEY,
    users INT,
    groups INT,
    agents INT,
    applications INT,
    oauth2_clients INT,
    active_sessions INT,
    consents INT,
    active_jobs INT,
    ssf_streams INT,
    audit_events_retained BIGINT,
    export_artifacts_bytes BIGINT,
    FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE TABLE tenant_usages (
    tenant_id UUID PRIMARY KEY,
    users INT NOT NULL DEFAULT 0 CHECK (users >= 0),
    groups INT NOT NULL DEFAULT 0 CHECK (groups >= 0),
    agents INT NOT NULL DEFAULT 0 CHECK (agents >= 0),
    applications INT NOT NULL DEFAULT 0 CHECK (applications >= 0),
    oauth2_clients INT NOT NULL DEFAULT 0 CHECK (oauth2_clients >= 0),
    active_sessions INT NOT NULL DEFAULT 0 CHECK (active_sessions >= 0),
    consents INT NOT NULL DEFAULT 0 CHECK (consents >= 0),
    active_jobs INT NOT NULL DEFAULT 0 CHECK (active_jobs >= 0),
    ssf_streams INT NOT NULL DEFAULT 0 CHECK (ssf_streams >= 0),
    audit_events_retained BIGINT NOT NULL DEFAULT 0 CHECK (audit_events_retained >= 0),
    export_artifacts_bytes BIGINT NOT NULL DEFAULT 0 CHECK (export_artifacts_bytes >= 0),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE TABLE tenant_brandings (
    tenant_id UUID PRIMARY KEY,
    product_name TEXT,
    logo_object_key TEXT,
    logo_url TEXT,
    favicon_object_key TEXT,
    favicon_url TEXT,
    primary_color TEXT,
    accent_color TEXT,
    footer_link_1_label TEXT,
    footer_link_1_url TEXT,
    footer_link_2_label TEXT,
    footer_link_2_url TEXT,
    footer_text TEXT,
    sign_in_aside_mode TEXT,
    sign_in_aside_title TEXT,
    sign_in_aside_text TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tenant_brandings_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT tenant_brandings_primary_color_format CHECK (primary_color IS NULL OR primary_color ~ '^#[0-9a-fA-F]{6}$'),
    CONSTRAINT tenant_brandings_accent_color_format CHECK (accent_color IS NULL OR accent_color ~ '^#[0-9a-fA-F]{6}$'),
    CONSTRAINT tenant_brandings_footer_link_1_complete CHECK ((footer_link_1_label IS NULL AND footer_link_1_url IS NULL) OR (footer_link_1_label IS NOT NULL AND footer_link_1_url IS NOT NULL)),
    CONSTRAINT tenant_brandings_footer_link_2_complete CHECK ((footer_link_2_label IS NULL AND footer_link_2_url IS NULL) OR (footer_link_2_label IS NOT NULL AND footer_link_2_url IS NOT NULL)),
    CONSTRAINT tenant_brandings_footer_link_1_label_length CHECK (footer_link_1_label IS NULL OR char_length(footer_link_1_label) <= 80),
    CONSTRAINT tenant_brandings_footer_link_2_label_length CHECK (footer_link_2_label IS NULL OR char_length(footer_link_2_label) <= 80),
    CONSTRAINT tenant_brandings_footer_link_1_url_length CHECK (footer_link_1_url IS NULL OR char_length(footer_link_1_url) <= 2048),
    CONSTRAINT tenant_brandings_footer_link_2_url_length CHECK (footer_link_2_url IS NULL OR char_length(footer_link_2_url) <= 2048),
    CONSTRAINT tenant_brandings_product_name_length CHECK (product_name IS NULL OR char_length(product_name) <= 80),
    CONSTRAINT tenant_brandings_footer_text_length CHECK (footer_text IS NULL OR char_length(footer_text) <= 280),
    CONSTRAINT tenant_brandings_sign_in_aside CHECK (
        (sign_in_aside_mode IS NULL AND sign_in_aside_title IS NULL AND sign_in_aside_text IS NULL)
        OR (sign_in_aside_mode IS NOT DISTINCT FROM 'hidden' AND sign_in_aside_title IS NULL AND sign_in_aside_text IS NULL)
        OR (sign_in_aside_mode IS NOT DISTINCT FROM 'custom'
            AND sign_in_aside_title IS NOT NULL AND char_length(sign_in_aside_title) BETWEEN 1 AND 80
            AND sign_in_aside_text IS NOT NULL AND char_length(sign_in_aside_text) BETWEEN 1 AND 280)
    )
);

CREATE TABLE notification_templates (
    tenant_id UUID NOT NULL,
    template_key TEXT NOT NULL CHECK (template_key IN (
        'account_security_alert', 'access_review_request', 'email_change_confirmation', 'email_verification',
        'lifecycle_workflow_notification', 'password_reset', 'provisioning_connection_quarantined'
    )),
    locale TEXT NOT NULL,
    subject TEXT NOT NULL,
    body_text TEXT NOT NULL,
    body_html TEXT NOT NULL,
    from_display_name TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, template_key, locale),
    CONSTRAINT notification_templates_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT notification_templates_locale_format CHECK (locale ~ '^[a-z]{2}$'),
    CONSTRAINT notification_templates_subject_length CHECK (char_length(subject) BETWEEN 1 AND 200),
    CONSTRAINT notification_templates_body_text_length CHECK (char_length(body_text) BETWEEN 1 AND 8000),
    CONSTRAINT notification_templates_body_html_length CHECK (char_length(body_html) BETWEEN 1 AND 20000),
    CONSTRAINT notification_templates_from_display_name_length
        CHECK (from_display_name IS NULL OR char_length(from_display_name) <= 80)
);

CREATE TABLE tenant_branding_assets (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('logo', 'favicon')),
    content_type TEXT NOT NULL,
    size_bytes INTEGER NOT NULL,
    data BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tenant_branding_assets_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE INDEX tenant_branding_assets_tenant_kind_idx
    ON tenant_branding_assets (tenant_id, kind);

CREATE TABLE users (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    preferred_username TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    name TEXT,
    given_name TEXT,
    family_name TEXT,
    email TEXT,
    email_verified BOOLEAN NOT NULL DEFAULT FALSE,
    mfa_enrolled BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    roles JSONB NOT NULL DEFAULT '[]'::jsonb,
    lifecycle JSONB NOT NULL DEFAULT jsonb_build_object('status', 'active'),
    attributes JSONB NOT NULL DEFAULT '{}'::jsonb,
    search_text TEXT GENERATED ALWAYS AS (
        lower(preferred_username || ' ' || coalesce(name, '') || ' ' ||
              coalesce(email, '') || ' ' || id::text || ' ' || roles::text)
    ) STORED,
    preferred_username_key TEXT NOT NULL,
    email_key TEXT,
    CONSTRAINT users_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT users_tenant_id_unique UNIQUE (tenant_id, id),
    CONSTRAINT users_preferred_username_length
        CHECK (char_length(preferred_username) BETWEEN 1 AND 100),
    CONSTRAINT users_name_length CHECK (name IS NULL OR char_length(name) <= 200),
    CONSTRAINT users_given_name_length
        CHECK (given_name IS NULL OR char_length(given_name) <= 100),
    CONSTRAINT users_family_name_length
        CHECK (family_name IS NULL OR char_length(family_name) <= 100),
    CONSTRAINT users_email_length CHECK (email IS NULL OR char_length(email) <= 254)
);

CREATE UNIQUE INDEX users_preferred_username_key_active_idx
    ON users (tenant_id, preferred_username_key)
    WHERE lifecycle->>'status' IS DISTINCT FROM 'deleted';

CREATE INDEX users_email_key_active_idx
    ON users (tenant_id, email_key)
    WHERE lifecycle->>'status' IS DISTINCT FROM 'deleted';

CREATE INDEX users_tenant_username_id_active_idx
    ON users (tenant_id, preferred_username, id)
    WHERE lifecycle->>'status' IS DISTINCT FROM 'deleted';

CREATE INDEX users_tenant_lifecycle_status_active_idx
    ON users (tenant_id, (coalesce(nullif(lifecycle->>'status', ''), 'active')))
    WHERE lifecycle->>'status' IS DISTINCT FROM 'deleted';

CREATE INDEX users_tenant_purge_candidates_idx
    ON users (tenant_id, id)
    WHERE lifecycle->>'status' = 'pending_deletion' OR lifecycle ? 'pending_purge';

CREATE INDEX users_search_text_trgm_idx
    ON users USING gin (search_text gin_trgm_ops)
    WHERE lifecycle->>'status' IS DISTINCT FROM 'deleted';

CREATE TABLE user_unique_attribute_values (
    tenant_id UUID NOT NULL,
    attribute_key TEXT NOT NULL,
    value TEXT NOT NULL,
    user_id UUID NOT NULL,
    CONSTRAINT user_unique_attribute_values_pkey PRIMARY KEY (tenant_id, attribute_key, value),
    CONSTRAINT user_unique_attribute_values_user_fkey
        FOREIGN KEY (tenant_id, user_id) REFERENCES users(tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX user_unique_attribute_values_user_idx
    ON user_unique_attribute_values (user_id);

CREATE TABLE mfa_factors (
    user_id UUID NOT NULL,
    type TEXT NOT NULL,
    secret TEXT,
    secret_key_version INTEGER,
    secret_ciphertext BYTEA,
    label TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    PRIMARY KEY (user_id, type),
    CONSTRAINT mfa_factors_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE mfa_enrollment_bypasses (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    issued_by UUID NOT NULL,
    issued_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    expired_at TIMESTAMPTZ,
    CONSTRAINT mfa_enrollment_bypasses_tenant_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT mfa_enrollment_bypasses_user_fkey FOREIGN KEY (tenant_id, user_id) REFERENCES users(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT mfa_enrollment_bypasses_issuer_fkey FOREIGN KEY (tenant_id, issued_by) REFERENCES users(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT mfa_enrollment_bypasses_expiry CHECK (expires_at > issued_at),
    CONSTRAINT mfa_enrollment_bypasses_terminal CHECK (num_nonnulls(consumed_at, revoked_at, expired_at) <= 1)
);

CREATE UNIQUE INDEX mfa_enrollment_bypasses_active_user_idx
    ON mfa_enrollment_bypasses (tenant_id, user_id)
    WHERE consumed_at IS NULL AND revoked_at IS NULL AND expired_at IS NULL;

CREATE TABLE webauthn_credentials (
    credential_id TEXT PRIMARY KEY,
    user_id UUID NOT NULL,
    public_key TEXT NOT NULL,
    sign_count BIGINT NOT NULL DEFAULT 0,
    transports TEXT[] NOT NULL DEFAULT '{}',
    aaguid TEXT,
    label TEXT,
    backup_eligible BOOLEAN NOT NULL DEFAULT false,
    backup_state BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    CONSTRAINT webauthn_credentials_credential_id_length
        CHECK (char_length(credential_id) <= 2048 AND octet_length(credential_id) <= 2048),
    CONSTRAINT webauthn_credentials_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX webauthn_credentials_user_id_idx ON webauthn_credentials (user_id);

CREATE TABLE recovery_codes (
    user_id UUID NOT NULL,
    code_hash TEXT NOT NULL,
    generated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    consumed_at TIMESTAMPTZ,
    PRIMARY KEY (user_id, code_hash),
    CONSTRAINT recovery_codes_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE trusted_devices (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    selector TEXT NOT NULL UNIQUE,
    verifier_hash TEXT NOT NULL,
    label TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    revoke_reason TEXT
        CHECK (revoke_reason IS NULL OR revoke_reason IN
            ('self_revoke', 'password_change', 'mfa_change', 'admin_revoke',
             'account_disabled', 'session_revoke')),
    CONSTRAINT trusted_devices_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT trusted_devices_user_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT trusted_devices_expiry CHECK (expires_at > created_at),
    CONSTRAINT trusted_devices_revocation
        CHECK ((revoked_at IS NULL AND revoke_reason IS NULL) OR (revoked_at IS NOT NULL AND revoke_reason IS NOT NULL))
);

CREATE INDEX trusted_devices_active_user_idx
    ON trusted_devices (tenant_id, user_id, last_used_at DESC)
    WHERE revoked_at IS NULL;

CREATE TABLE notification_preferences (
    user_id UUID PRIMARY KEY,
    disabled_categories TEXT[] NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT notification_preferences_user_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT notification_preferences_categories
        CHECK (disabled_categories <@ ARRAY['new_device_sign_in', 'session_revoked'])
);

CREATE TABLE known_sign_in_devices (
    user_id UUID NOT NULL,
    device_hash TEXT NOT NULL,
    label TEXT,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, device_hash),
    CONSTRAINT known_sign_in_devices_user_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX known_sign_in_devices_idle_idx
    ON known_sign_in_devices (last_seen_at);

CREATE TABLE familiar_sign_in_properties (
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('device', 'network')),
    value_hash TEXT NOT NULL,
    first_seen_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, user_id, kind, value_hash),
    CONSTRAINT familiar_sign_in_properties_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT familiar_sign_in_properties_user_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX familiar_sign_in_properties_idle_idx
    ON familiar_sign_in_properties (last_seen_at);

CREATE TABLE signing_keys (
    kid TEXT PRIMARY KEY,
    tenant_id UUID NOT NULL,
    alg TEXT NOT NULL,
    provider TEXT NOT NULL DEFAULT 'database',
    key_usage TEXT NOT NULL DEFAULT 'signing',
    scope_id TEXT NOT NULL DEFAULT 'default',
    public_jwk JSONB NOT NULL,
    private_jwk JSONB NOT NULL,
    certificate_der BYTEA,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    prepared BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    retired_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    archived_at TIMESTAMPTZ,
    CONSTRAINT signing_keys_kid_length
        CHECK (char_length(kid) <= 64 AND octet_length(kid) <= 64),
    CONSTRAINT signing_keys_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX signing_keys_single_active_idx
    ON signing_keys (tenant_id, key_usage, scope_id, active)
    WHERE active;

CREATE UNIQUE INDEX signing_keys_single_prepared_idx
    ON signing_keys (tenant_id, key_usage, scope_id)
    WHERE prepared AND archived_at IS NULL;

CREATE TABLE vault_signing_key_sets (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    key_usage TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    state JSONB NOT NULL,
    PRIMARY KEY (tenant_id, key_usage, scope_id)
);

CREATE TABLE tenant_data_encryption_keys (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    version INTEGER NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'retiring', 'disabled', 'destroyed')),
    wrapped_dek BYTEA,
    master_key_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    activated_at TIMESTAMPTZ,
    disabled_at TIMESTAMPTZ,
    destroyed_at TIMESTAMPTZ,
    CONSTRAINT tenant_data_encryption_keys_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT tenant_data_encryption_keys_tenant_version_key
        UNIQUE (tenant_id, version)
);

CREATE UNIQUE INDEX tenant_data_encryption_keys_single_active_idx
    ON tenant_data_encryption_keys (tenant_id)
    WHERE status = 'active';

CREATE TABLE password_history (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    encoded TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT password_history_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX password_history_user_id_created_at_idx
    ON password_history (user_id, created_at DESC, id DESC);

CREATE TABLE password_reset_tokens (
    token_hash TEXT PRIMARY KEY,
    id UUID NOT NULL,
    user_id UUID NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('password_reset')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    CONSTRAINT password_reset_tokens_id_unique UNIQUE (id),
    CONSTRAINT password_reset_tokens_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX password_reset_tokens_user_id_idx ON password_reset_tokens (user_id);
CREATE INDEX password_reset_tokens_expires_at_idx ON password_reset_tokens (expires_at);

CREATE TABLE authentication_sessions (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    auth_time BIGINT NOT NULL,
    amr TEXT[] NOT NULL,
    acr TEXT NOT NULL,
    authentication_pending BOOLEAN NOT NULL DEFAULT FALSE,
    pending_purpose TEXT NOT NULL DEFAULT 'None'
        CHECK (pending_purpose IN ('None', 'Challenge', 'Enrollment')),
    enrollment_deadline TIMESTAMPTZ,
    enrollment_bypass_id UUID,
    step_up_at BIGINT NOT NULL DEFAULT 0,
    sign_in_risk_level TEXT
        CHECK (sign_in_risk_level IS NULL OR sign_in_risk_level IN ('none', 'low', 'medium', 'high')),
    sign_in_risk_signals TEXT[] NOT NULL DEFAULT '{}',
    expires_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ,
    revoke_reason TEXT
        CHECK (revoke_reason IS NULL OR revoke_reason IN
            ('logout', 'idle', 'absolute', 'self_revoke', 'admin_revoke',
             'password_change', 'mfa_change', 'other')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT authentication_sessions_revoke_pair
        CHECK ((revoked_at IS NULL AND revoke_reason IS NULL) OR (revoked_at IS NOT NULL AND revoke_reason IS NOT NULL)),
    CONSTRAINT authentication_sessions_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT authentication_sessions_user_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX authentication_sessions_active_user_idx
    ON authentication_sessions (tenant_id, user_id, auth_time DESC, id DESC)
    WHERE revoked_at IS NULL;
CREATE INDEX authentication_sessions_active_tenant_idx
    ON authentication_sessions (tenant_id, expires_at)
    WHERE revoked_at IS NULL;
CREATE INDEX authentication_sessions_expires_at_idx ON authentication_sessions (expires_at);

CREATE TABLE identity_provider_connections (
    id TEXT NOT NULL,
    tenant_id UUID NOT NULL,
    display_name TEXT NOT NULL,
    protocol TEXT NOT NULL CHECK (protocol IN ('oidc', 'saml')),
    status TEXT NOT NULL CHECK (status IN ('active', 'disabled')),
    issuer TEXT NOT NULL,
    client_id TEXT,
    secret_reference TEXT,
    secret_key_version INTEGER,
    secret_ciphertext BYTEA,
    authorization_endpoint TEXT,
    token_endpoint TEXT,
    token_endpoint_auth_method TEXT
        CHECK (token_endpoint_auth_method IN ('client_secret_basic', 'client_secret_post')),
    jwks_uri TEXT,
    saml_sso_url TEXT,
    saml_entity_id TEXT,
    saml_signing_certificates JSONB NOT NULL DEFAULT '[]'::jsonb,
    claim_mapping JSONB NOT NULL,
    linking_policy TEXT NOT NULL CHECK (linking_policy IN ('none', 'verified_email')),
    jit_provisioning BOOLEAN NOT NULL DEFAULT FALSE,
    allowed_email_domains JSONB NOT NULL DEFAULT '[]'::jsonb,
    metadata_refreshed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (id),
    CONSTRAINT identity_provider_connections_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE INDEX identity_provider_connections_tenant_idx
    ON identity_provider_connections (tenant_id);

CREATE TABLE federated_identities (
    tenant_id UUID NOT NULL,
    provider_id TEXT NOT NULL,
    external_subject TEXT NOT NULL,
    local_user_id UUID NOT NULL,
    linked_at TIMESTAMPTZ NOT NULL,
    last_login_at TIMESTAMPTZ,
    PRIMARY KEY (tenant_id, provider_id, external_subject),
    CONSTRAINT federated_identities_external_subject_length
        CHECK (char_length(external_subject) <= 512 AND octet_length(external_subject) <= 1024),
    CONSTRAINT federated_identities_tenant_id_provider_id_local_user_id_key
        UNIQUE (tenant_id, provider_id, local_user_id),
    CONSTRAINT federated_identities_provider_fkey
        FOREIGN KEY (provider_id)
        REFERENCES identity_provider_connections(id) ON DELETE RESTRICT,
    CONSTRAINT federated_identities_user_fkey
        FOREIGN KEY (local_user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE federated_login_attempts (
    tenant_id UUID NOT NULL,
    state TEXT NOT NULL,
    provider_id TEXT NOT NULL,
    protocol TEXT NOT NULL CHECK (protocol IN ('oidc', 'saml')),
    nonce TEXT,
    pkce_verifier TEXT,
    request_id TEXT,
    return_to TEXT,
    link_user_id UUID,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    PRIMARY KEY (tenant_id, state),
    CONSTRAINT federated_login_attempts_provider_fkey
        FOREIGN KEY (provider_id)
        REFERENCES identity_provider_connections(id) ON DELETE CASCADE,
    CONSTRAINT federated_login_attempts_user_fkey
        FOREIGN KEY (link_user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE federated_response_replays (
    tenant_id UUID NOT NULL,
    response_id TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, response_id),
    CONSTRAINT federated_response_replays_response_id_length
        CHECK (char_length(response_id) <= 256 AND octet_length(response_id) <= 256),
    CONSTRAINT federated_response_replays_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE TABLE groups (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    name TEXT NOT NULL,
    description TEXT,
    email TEXT,
    attributes JSONB NOT NULL DEFAULT '{}'::jsonb,
    roles JSONB NOT NULL DEFAULT '[]'::jsonb,
    membership_type TEXT NOT NULL DEFAULT 'manual' CHECK (membership_type IN ('manual','dynamic')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    name_key TEXT NOT NULL,
    upstream_managed BOOLEAN NOT NULL DEFAULT FALSE,
    role_delegation JSONB,
    member_type TEXT NOT NULL DEFAULT 'user' CHECK (member_type IN ('user','agent')),
    CONSTRAINT groups_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT groups_tenant_id_id_unique UNIQUE (tenant_id, id),
    CONSTRAINT groups_tenant_name_key UNIQUE (tenant_id, name_key),
    CONSTRAINT groups_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT groups_description_length
        CHECK (description IS NULL OR char_length(description) <= 500),
    CONSTRAINT groups_email_length CHECK (email IS NULL OR char_length(email) <= 254),
    CONSTRAINT groups_agent_members_manual CHECK (
        member_type = 'user'
        OR (membership_type = 'manual' AND NOT upstream_managed AND jsonb_array_length(roles) = 0)
    )
);

CREATE TABLE group_members (
    group_id UUID NOT NULL,
    user_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','dynamic_rule')),
    rule_version BIGINT,
    PRIMARY KEY (group_id, user_id),
    CONSTRAINT group_members_group_id_fkey
        FOREIGN KEY (group_id) REFERENCES groups(id) ON DELETE CASCADE,
    CONSTRAINT group_members_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX group_members_user_id_idx ON group_members (user_id);

CREATE TABLE dynamic_group_rules (
    group_id UUID PRIMARY KEY REFERENCES groups(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    expression TEXT NOT NULL CHECK (char_length(expression) BETWEEN 1 AND 4096),
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    version BIGINT NOT NULL CHECK (version > 0),
    referenced_attributes JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT dynamic_group_rules_tenant_id_group_id_key
        UNIQUE (tenant_id, group_id)
);

CREATE TABLE tenant_user_attribute_schemas (
    tenant_id UUID PRIMARY KEY,
    attributes JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tenant_user_attribute_schemas_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE TABLE tenant_group_attribute_schemas (
    tenant_id UUID PRIMARY KEY,
    attributes JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tenant_group_attribute_schemas_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE TABLE role_definitions (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT role_definitions_tenant_id_name_key UNIQUE (tenant_id, name),
    CONSTRAINT role_definitions_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE TABLE email_change_tokens (
    token_hash TEXT PRIMARY KEY,
    id UUID NOT NULL,
    user_id UUID NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('email_change')),
    new_email TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    CONSTRAINT email_change_tokens_id_unique UNIQUE (id),
    CONSTRAINT email_change_tokens_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX email_change_tokens_user_id_idx ON email_change_tokens (user_id);
CREATE INDEX email_change_tokens_expires_at_idx ON email_change_tokens (expires_at);

CREATE TABLE audit_events (
    id UUID PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    type TEXT NOT NULL,
    user_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    occurred_at TIMESTAMPTZ NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX audit_events_tenant_occurred_idx
    ON audit_events (tenant_id, occurred_at DESC, id DESC);
CREATE INDEX audit_events_type_idx ON audit_events (type);
CREATE INDEX audit_events_user_id_idx ON audit_events (user_id) WHERE user_id IS NOT NULL;

CREATE TABLE authentication_event_buckets (
    tenant_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    key_hash TEXT NOT NULL,
    window_start TIMESTAMPTZ NOT NULL,
    count BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    first_seen TIMESTAMPTZ NOT NULL,
    last_seen TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, kind, key_hash, window_start)
);

CREATE INDEX authentication_event_buckets_window_idx
    ON authentication_event_buckets (tenant_id, window_start DESC, kind DESC, key_hash DESC);

CREATE TABLE tenant_correlation_salts (
    tenant_id TEXT PRIMARY KEY,
    salt BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE audit_event_search_attributes (
    event_id UUID NOT NULL REFERENCES audit_events(id) ON DELETE CASCADE,
    tenant_id TEXT NOT NULL,
    attr_name TEXT NOT NULL,
    attr_value TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (event_id, attr_name, attr_value)
);

CREATE INDEX audit_event_search_attributes_lookup_idx
    ON audit_event_search_attributes (tenant_id, attr_name, attr_value, occurred_at DESC);

CREATE TABLE agents (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    name TEXT NOT NULL,
    description TEXT,
    kind TEXT NOT NULL,
    owner_user_id UUID,
    owner_group_id UUID,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'disabled', 'killed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    disabled_at TIMESTAMPTZ,
    killed_at TIMESTAMPTZ,
    name_key TEXT NOT NULL,
    CONSTRAINT agents_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT agents_owner_fkey
        FOREIGN KEY (owner_user_id)
        REFERENCES users(id) ON DELETE RESTRICT,
    CONSTRAINT agents_tenant_id_id_unique UNIQUE (tenant_id, id),
    CONSTRAINT agents_tenant_name_key UNIQUE (tenant_id, name_key),
    CONSTRAINT agents_owner_exactly_one CHECK (num_nonnulls(owner_user_id, owner_group_id) = 1),
    CONSTRAINT agents_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT agents_description_length
        CHECK (description IS NULL OR char_length(description) <= 500)
);

CREATE TABLE group_agent_members (
    tenant_id UUID NOT NULL,
    group_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (group_id, agent_id),
    CONSTRAINT group_agent_members_group_fkey
        FOREIGN KEY (tenant_id, group_id) REFERENCES groups(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT group_agent_members_agent_fkey
        FOREIGN KEY (tenant_id, agent_id) REFERENCES agents(tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX group_agent_members_agent_idx ON group_agent_members (tenant_id, agent_id);

CREATE TABLE mcp_resource_servers (
    tenant_id UUID NOT NULL,
    id UUID PRIMARY KEY,
    resource TEXT NOT NULL,
    name TEXT NOT NULL,
    scopes JSONB NOT NULL,
    state TEXT NOT NULL DEFAULT 'active'
        CHECK (state IN ('active', 'disabled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    scope_hints JSONB,
    access_token_ttl_seconds INTEGER NOT NULL DEFAULT 600 CHECK (access_token_ttl_seconds BETWEEN 60 AND 600),
    dpop_bound_access_tokens_required BOOLEAN NOT NULL DEFAULT true,
    CONSTRAINT mcp_resource_servers_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT mcp_resource_servers_tenant_resource_unique
        UNIQUE (tenant_id, resource),
    CONSTRAINT mcp_resource_servers_name_length CHECK (char_length(name) BETWEEN 1 AND 200)
);

CREATE TABLE mcp_gateways (
    tenant_id UUID NOT NULL,
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    hosting TEXT NOT NULL
        CHECK (hosting IN ('managed', 'self_hosted')),
    client_id TEXT NOT NULL,
    upstreams JSONB NOT NULL DEFAULT '[]',
    aggregations JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT mcp_gateways_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT mcp_gateways_tenant_client_unique
        UNIQUE (tenant_id, client_id),
    CONSTRAINT mcp_gateways_name_length CHECK (char_length(name) BETWEEN 1 AND 200)
);

CREATE TABLE mcp_gateway_routes (
    tenant_id UUID NOT NULL,
    gateway_id UUID NOT NULL,
    path TEXT NOT NULL,
    managed BOOLEAN NOT NULL,
    resource_server_id UUID NOT NULL,
    PRIMARY KEY (gateway_id, path),
    CONSTRAINT mcp_gateway_routes_gateway_id_fkey
        FOREIGN KEY (gateway_id) REFERENCES mcp_gateways(id) ON DELETE CASCADE,
    CONSTRAINT mcp_gateway_routes_resource_server_id_fkey
        FOREIGN KEY (resource_server_id) REFERENCES mcp_resource_servers(id) ON DELETE RESTRICT,
    CONSTRAINT mcp_gateway_routes_tenant_resource_server_unique
        UNIQUE (tenant_id, resource_server_id)
);

CREATE UNIQUE INDEX mcp_gateway_routes_managed_path_unique
    ON mcp_gateway_routes (tenant_id, path) WHERE managed;

CREATE TABLE agent_guardrail_policies (
    tenant_id UUID NOT NULL,
    scope_key TEXT NOT NULL,
    agent_id UUID,
    limits JSONB NOT NULL,
    version TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, scope_key),
    CONSTRAINT agent_guardrail_policies_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT agent_guardrail_policies_agent_id_fkey
        FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE,
    CONSTRAINT agent_guardrail_policies_scope_matches_agent
        CHECK (scope_key = COALESCE(agent_id::text, ''))
);

CREATE TABLE cross_app_access_issue_policies (
    tenant_id UUID NOT NULL,
    id UUID PRIMARY KEY,
    client_id TEXT NOT NULL,
    audience TEXT NOT NULL,
    relying_party_client_id TEXT NOT NULL,
    target_client_id TEXT NOT NULL,
    resources JSONB NOT NULL,
    scopes JSONB NOT NULL,
    authorization_detail_types JSONB NOT NULL DEFAULT '[]',
    release_email BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT cross_app_access_issue_policies_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT cross_app_access_issue_policies_unique
        UNIQUE (tenant_id, client_id, audience)
);

CREATE TABLE cross_app_access_redeem_policies (
    tenant_id UUID NOT NULL,
    id UUID PRIMARY KEY,
    provider_id TEXT NOT NULL,
    client_id TEXT NOT NULL,
    scopes JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT cross_app_access_redeem_policies_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT cross_app_access_redeem_policies_unique
        UNIQUE (tenant_id, provider_id, client_id)
);

CREATE TABLE applications (
    tenant_id UUID NOT NULL,
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('federated', 'weblink', 'service')),
    status TEXT NOT NULL CHECK (status IN ('active', 'disabled')),
    protocol_type TEXT,
    icon_url TEXT NOT NULL DEFAULT '',
    icon_object_key TEXT NOT NULL DEFAULT '',
    launch_url TEXT NOT NULL DEFAULT '',
    category_ids TEXT[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT applications_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT applications_protocol_kind_check CHECK (
        (kind = 'weblink' AND protocol_type IS NULL)
        OR (kind = 'service' AND protocol_type = 'oidc')
        OR (kind = 'federated' AND protocol_type IN ('oidc', 'saml', 'wsfed'))
    ),
    CONSTRAINT applications_protocol_identity_unique
        UNIQUE (id, tenant_id, protocol_type)
);

CREATE INDEX applications_tenant_name_id_idx ON applications (tenant_id, name, id);

CREATE TABLE oauth2_clients (
    tenant_id UUID NOT NULL,
    client_id TEXT NOT NULL,
    application_id UUID UNIQUE,
    application_protocol_type TEXT NOT NULL DEFAULT 'oidc'
        CHECK (application_protocol_type = 'oidc'),
    client_secret_hash TEXT,
    client_name TEXT,
    client_type TEXT NOT NULL CHECK (client_type IN ('public', 'confidential')),
    redirect_uris JSONB NOT NULL,
    grant_types JSONB NOT NULL,
    response_types JSONB NOT NULL DEFAULT '[]'::jsonb,
    token_endpoint_auth_method TEXT NOT NULL,
    scope TEXT NOT NULL,
    jwks_uri TEXT,
    jwks JSONB,
    tls_client_auth_subject_dn TEXT,
    id_token_signed_response_alg TEXT NOT NULL DEFAULT 'PS256',
    require_pushed_authorization_requests BOOLEAN NOT NULL DEFAULT FALSE,
    require_pkce BOOLEAN NOT NULL DEFAULT FALSE,
    dpop_bound_access_tokens BOOLEAN NOT NULL DEFAULT FALSE,
    fapi_profile TEXT NOT NULL DEFAULT 'none',
    backchannel_logout_uri TEXT,
    backchannel_logout_session_required BOOLEAN NOT NULL DEFAULT FALSE,
    frontchannel_logout_uri TEXT,
    frontchannel_logout_session_required BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    first_party BOOLEAN NOT NULL DEFAULT FALSE,
    claim_policy JSONB,
    mcp_entitlement_resource_ids TEXT[] NOT NULL DEFAULT '{}',
    post_logout_redirect_uris JSONB,
    metadata_document BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (tenant_id, client_id),
    CONSTRAINT oauth2_clients_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT oauth2_clients_application_fkey
        FOREIGN KEY (application_id, tenant_id, application_protocol_type)
        REFERENCES applications(id, tenant_id, protocol_type) ON DELETE CASCADE,
    CONSTRAINT oauth2_clients_client_id_length
        CHECK (char_length(client_id) <= 2048 AND octet_length(client_id) <= 2048),
    CONSTRAINT oauth2_clients_client_name_length
        CHECK (client_name IS NULL OR char_length(client_name) <= 200),
    CONSTRAINT oauth2_clients_tls_client_auth_subject_dn_length
        CHECK (tls_client_auth_subject_dn IS NULL OR char_length(tls_client_auth_subject_dn) <= 2048)
);

CREATE INDEX oauth2_clients_application_id_idx
    ON oauth2_clients (application_id) WHERE application_id IS NOT NULL;

CREATE UNIQUE INDEX oauth2_clients_registered_id_key
    ON oauth2_clients (client_id) WHERE NOT metadata_document;

CREATE TABLE oauth2_client_sessions (
    tenant_id UUID NOT NULL,
    sid UUID NOT NULL,
    client_id TEXT NOT NULL,
    first_issued_at TIMESTAMPTZ NOT NULL,
    last_issued_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, sid, client_id),
    CONSTRAINT oauth2_client_sessions_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT oauth2_client_sessions_sid_fkey
        FOREIGN KEY (sid) REFERENCES authentication_sessions(id) ON DELETE CASCADE,
    CONSTRAINT oauth2_client_sessions_client_id_fkey
        FOREIGN KEY (tenant_id, client_id) REFERENCES oauth2_clients(tenant_id, client_id) ON DELETE CASCADE
);

CREATE INDEX oauth2_client_sessions_sid_idx ON oauth2_client_sessions (tenant_id, sid);

CREATE TABLE oauth2_client_secrets (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    client_id TEXT NOT NULL,
    secret_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    CONSTRAINT oauth2_client_secrets_client_id_fkey
        FOREIGN KEY (tenant_id, client_id) REFERENCES oauth2_clients(tenant_id, client_id) ON DELETE CASCADE,
    CONSTRAINT oauth2_client_secrets_expiry_after_creation
        CHECK (expires_at IS NULL OR expires_at > created_at)
);

CREATE INDEX oauth2_client_secrets_client_id_idx ON oauth2_client_secrets (client_id);

CREATE TABLE consents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    client_id TEXT,
    agent_id UUID,
    scopes JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    granted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    CONSTRAINT consents_client_or_agent_check
        CHECK ((client_id IS NULL) <> (agent_id IS NULL)),
    CONSTRAINT consents_client_fkey
        FOREIGN KEY (tenant_id, client_id)
        REFERENCES oauth2_clients(tenant_id, client_id) ON DELETE RESTRICT,
    CONSTRAINT consents_agent_fkey
        FOREIGN KEY (tenant_id, agent_id)
        REFERENCES agents(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT consents_user_fkey
        FOREIGN KEY (tenant_id, user_id)
        REFERENCES users(tenant_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX consents_user_client_key ON consents (user_id, client_id) WHERE client_id IS NOT NULL;
CREATE UNIQUE INDEX consents_user_agent_key ON consents (user_id, agent_id) WHERE agent_id IS NOT NULL;

CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    hash TEXT NOT NULL,
    family_id UUID NOT NULL,
    parent_id UUID,
    client_id TEXT NOT NULL,
    user_id UUID NOT NULL,
    scopes JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    issued_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    absolute_expires_at TIMESTAMPTZ NOT NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    rotated BOOLEAN NOT NULL DEFAULT FALSE,
    sender_constraint JSONB,
    sid UUID,
    resource TEXT,
    auth_time BIGINT,
    amr TEXT[],
    acr TEXT,
    CONSTRAINT refresh_tokens_hash_key UNIQUE (hash),
    CONSTRAINT refresh_tokens_parent_id_fkey
        FOREIGN KEY (parent_id) REFERENCES refresh_tokens(id) ON DELETE NO ACTION,
    CONSTRAINT refresh_tokens_client_fkey
        FOREIGN KEY (tenant_id, client_id)
        REFERENCES oauth2_clients(tenant_id, client_id) ON DELETE RESTRICT,
    CONSTRAINT refresh_tokens_user_fkey
        FOREIGN KEY (tenant_id, user_id)
        REFERENCES users(tenant_id, id) ON DELETE RESTRICT
);

CREATE INDEX refresh_tokens_family_id_idx ON refresh_tokens (family_id);
CREATE INDEX refresh_tokens_user_id_idx ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_client_id_idx ON refresh_tokens (client_id);
CREATE INDEX refresh_tokens_sid_idx ON refresh_tokens (sid) WHERE sid IS NOT NULL;

CREATE TABLE agent_credential_bindings (
    tenant_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    client_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (agent_id, client_id),
    CONSTRAINT agent_credential_bindings_client_id_key UNIQUE (client_id),
    CONSTRAINT agent_credential_bindings_agent_id_fkey
        FOREIGN KEY (tenant_id, agent_id) REFERENCES agents(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT agent_credential_bindings_client_fkey
        FOREIGN KEY (tenant_id, client_id)
        REFERENCES oauth2_clients(tenant_id, client_id) ON DELETE RESTRICT
);

CREATE INDEX agent_credential_bindings_client_idx
    ON agent_credential_bindings (client_id);

CREATE TABLE agent_observations (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    external_registration_id TEXT,
    display_name TEXT,
    resources JSONB NOT NULL DEFAULT '[]'::jsonb,
    responsible_candidate TEXT,
    observed_at TIMESTAMPTZ NOT NULL,
    source_token_id TEXT NOT NULL,
    excluded BOOLEAN NOT NULL DEFAULT FALSE,
    confirmed_agent_id UUID,
    decided_at TIMESTAMPTZ,
    decided_by_user_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT agent_observations_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT agent_observations_confirmed_agent_fkey
        FOREIGN KEY (confirmed_agent_id) REFERENCES agents(id) ON DELETE SET NULL,
    CONSTRAINT agent_observations_tenant_issuer_subject_key UNIQUE (tenant_id, issuer, subject),
    CONSTRAINT agent_observations_one_decision
        CHECK (NOT (excluded AND confirmed_agent_id IS NOT NULL))
);

CREATE INDEX agent_observations_tenant_subject_idx
    ON agent_observations (tenant_id, subject, id);
CREATE INDEX agent_observations_confirmed_agent_idx
    ON agent_observations (confirmed_agent_id) WHERE confirmed_agent_id IS NOT NULL;
CREATE INDEX agent_observations_unconfirmed_observed_at_idx
    ON agent_observations (observed_at) WHERE confirmed_agent_id IS NULL;

CREATE TABLE workload_trust_bundles (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    name TEXT NOT NULL,
    profile TEXT NOT NULL DEFAULT 'oidc'
        CHECK (profile IN ('oidc', 'spiffe')),
    trust_domain TEXT NOT NULL,
    issuer TEXT,
    jwks_uri TEXT,
    jwks JSONB,
    accepted_audiences JSONB NOT NULL,
    max_subject_token_ttl_seconds INTEGER NOT NULL DEFAULT 3600,
    status TEXT NOT NULL DEFAULT 'enabled'
        CHECK (status IN ('enabled', 'disabled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    jwks_cached_at TIMESTAMPTZ,
    jwks_cached JSONB,
    CONSTRAINT workload_trust_bundles_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT workload_trust_bundles_tenant_name_key UNIQUE (tenant_id, name),
    CONSTRAINT workload_trust_bundles_tenant_issuer_key UNIQUE (tenant_id, issuer),
    CONSTRAINT workload_trust_bundles_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT workload_trust_bundles_trust_domain_length
        CHECK (char_length(trust_domain) BETWEEN 1 AND 255),
    CONSTRAINT workload_trust_bundles_oidc_issuer_required
        CHECK (profile <> 'oidc' OR issuer IS NOT NULL)
);

CREATE UNIQUE INDEX workload_trust_bundles_tenant_spiffe_trust_domain_key
    ON workload_trust_bundles (tenant_id, trust_domain) WHERE profile = 'spiffe';

CREATE TABLE workload_wag_settings (
    tenant_id UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    revision BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE workload_wag_providers (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    issuer TEXT NOT NULL CHECK (octet_length(issuer) BETWEEN 1 AND 2048),
    profile TEXT NOT NULL DEFAULT 'wag' CHECK (profile IN ('claude_managed_agents', 'wag')),
    issuer_partition JSONB,
    audience_tenant TEXT NOT NULL DEFAULT '',
    jwks JSONB NOT NULL,
    jwks_uri TEXT NOT NULL DEFAULT '',
    policies JSONB NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    revision BIGINT NOT NULL DEFAULT 1
);
CREATE INDEX workload_wag_providers_tenant_issuer_idx ON workload_wag_providers (tenant_id, issuer);

CREATE TABLE workload_wag_redemptions (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    replay_key TEXT NOT NULL CHECK (octet_length(replay_key) = 43),
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, replay_key)
);
CREATE INDEX workload_wag_redemptions_expires_at_idx ON workload_wag_redemptions (expires_at);

CREATE TABLE agent_workload_bindings (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    trust_bundle_id UUID NOT NULL,
    subject_pattern TEXT NOT NULL,
    agent_id UUID NOT NULL,
    status TEXT NOT NULL DEFAULT 'enabled'
        CHECK (status IN ('enabled', 'disabled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    disabled_at TIMESTAMPTZ,
    CONSTRAINT agent_workload_bindings_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT agent_workload_bindings_trust_bundle_fkey
        FOREIGN KEY (trust_bundle_id) REFERENCES workload_trust_bundles(id) ON DELETE CASCADE,
    CONSTRAINT agent_workload_bindings_agent_fkey
        FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE RESTRICT,
    CONSTRAINT agent_workload_bindings_bundle_pattern_key
        UNIQUE (trust_bundle_id, subject_pattern),
    CONSTRAINT agent_workload_bindings_subject_pattern_length
        CHECK (char_length(subject_pattern) BETWEEN 1 AND 500)
);

CREATE INDEX agent_workload_bindings_agent_idx
    ON agent_workload_bindings (agent_id);

CREATE TABLE application_icons (
    id UUID PRIMARY KEY,
    application_id UUID NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes INTEGER NOT NULL,
    data BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT application_icons_application_fkey
        FOREIGN KEY (application_id)
        REFERENCES applications (id) ON DELETE CASCADE
);

CREATE INDEX application_icons_application_idx
    ON application_icons (application_id);

CREATE TABLE application_sign_in_policies (
    application_id UUID PRIMARY KEY,
    rules JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT application_sign_in_policies_application_fkey
        FOREIGN KEY (application_id)
        REFERENCES applications (id) ON DELETE CASCADE
);

CREATE TABLE agent_sign_in_policies (
    agent_id UUID PRIMARY KEY,
    rules JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT agent_sign_in_policies_agent_fkey
        FOREIGN KEY (agent_id)
        REFERENCES agents (id) ON DELETE CASCADE
);

CREATE TABLE tenant_default_sign_in_policies (
    tenant_id UUID PRIMARY KEY,
    rules JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tenant_default_sign_in_policies_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE TABLE application_assignments (
    application_id UUID NOT NULL,
    subject_type TEXT NOT NULL,
    subject_id UUID NOT NULL,
    visibility TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (application_id, subject_type, subject_id),
    CHECK (subject_type IN ('user', 'group')),
    CHECK (visibility IN ('visible', 'hidden')),
    CONSTRAINT application_assignments_application_fkey
        FOREIGN KEY (application_id)
        REFERENCES applications (id) ON DELETE CASCADE
);

CREATE INDEX application_assignments_subject_idx
    ON application_assignments (subject_type, subject_id);

CREATE TABLE saml_identity_provider_profiles (
    tenant_id UUID NOT NULL,
    profile_id TEXT NOT NULL,
    name TEXT NOT NULL,
    mode TEXT NOT NULL CHECK (mode IN ('shared', 'dedicated')),
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, profile_id),
    CHECK ((profile_id = 'default' AND is_default) OR (profile_id <> 'default' AND NOT is_default)),
    CHECK (NOT is_default OR mode = 'shared'),
    CONSTRAINT saml_identity_provider_profiles_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX saml_identity_provider_profiles_single_default_idx
    ON saml_identity_provider_profiles (tenant_id) WHERE is_default;
CREATE FUNCTION create_default_saml_identity_provider_profile()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO saml_identity_provider_profiles
        (tenant_id, profile_id, name, mode, is_default)
    VALUES (NEW.id, 'default', 'Default', 'shared', TRUE);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER tenants_create_default_saml_identity_provider_profile
AFTER INSERT ON tenants
FOR EACH ROW EXECUTE FUNCTION create_default_saml_identity_provider_profile();

CREATE TABLE saml_service_providers (
    tenant_id UUID NOT NULL,
    entity_id TEXT NOT NULL,
    idp_profile_id TEXT NOT NULL DEFAULT 'default',
    application_id UUID UNIQUE,
    application_protocol_type TEXT NOT NULL DEFAULT 'saml'
        CHECK (application_protocol_type = 'saml'),
    display_name TEXT NOT NULL DEFAULT '',
    acs_urls JSONB NOT NULL DEFAULT '[]'::jsonb,
    slo_url TEXT NOT NULL DEFAULT '',
    audience TEXT NOT NULL DEFAULT '',
    claim_policy JSONB NOT NULL,
    sign_assertion BOOLEAN NOT NULL DEFAULT TRUE,
    sign_response BOOLEAN NOT NULL DEFAULT FALSE,
    want_authn_requests_signed BOOLEAN NOT NULL DEFAULT FALSE,
    authn_request_signing_certificate_pem TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, entity_id),
    CONSTRAINT saml_service_providers_entity_id_length
        CHECK (char_length(entity_id) <= 2048 AND octet_length(entity_id) <= 2048),
    CONSTRAINT saml_service_providers_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT saml_service_providers_idp_profile_fkey
        FOREIGN KEY (tenant_id, idp_profile_id)
        REFERENCES saml_identity_provider_profiles (tenant_id, profile_id) ON DELETE RESTRICT,
    CONSTRAINT saml_service_providers_application_fkey
        FOREIGN KEY (application_id, tenant_id, application_protocol_type)
        REFERENCES applications(id, tenant_id, protocol_type) ON DELETE CASCADE
);

CREATE INDEX saml_service_providers_application_id_idx
    ON saml_service_providers (application_id) WHERE application_id IS NOT NULL;

CREATE TABLE wsfed_relying_parties (
    tenant_id UUID NOT NULL,
    wtrealm TEXT NOT NULL,
    application_id UUID UNIQUE,
    application_protocol_type TEXT NOT NULL DEFAULT 'wsfed'
        CHECK (application_protocol_type = 'wsfed'),
    display_name TEXT NOT NULL DEFAULT '',
    reply_urls JSONB NOT NULL DEFAULT '[]'::jsonb,
    audience TEXT NOT NULL DEFAULT '',
    token_type TEXT NOT NULL DEFAULT '',
    claim_policy JSONB NOT NULL,
    entra_profile JSONB,
    username_token_identifier JSONB,
    entra_application_key TEXT NOT NULL GENERATED ALWAYS AS (
        CASE WHEN entra_profile IS NULL THEN '' ELSE COALESCE(application_id::text, '') END
    ) STORED,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, wtrealm, entra_application_key),
    CONSTRAINT wsfed_relying_parties_wtrealm_length
        CHECK (char_length(wtrealm) <= 2048 AND octet_length(wtrealm) <= 2048),
    CONSTRAINT wsfed_relying_parties_entra_application_check
        CHECK (entra_profile IS NULL OR application_id IS NOT NULL),
    CONSTRAINT wsfed_relying_parties_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT wsfed_relying_parties_application_fkey
        FOREIGN KEY (application_id, tenant_id, application_protocol_type)
        REFERENCES applications(id, tenant_id, protocol_type) ON DELETE CASCADE
);

CREATE INDEX wsfed_relying_parties_application_id_idx
    ON wsfed_relying_parties (application_id) WHERE application_id IS NOT NULL;

CREATE UNIQUE INDEX wsfed_relying_parties_entra_tenant_key
    ON wsfed_relying_parties (tenant_id, (entra_profile ->> 'entra_tenant_id')) WHERE entra_profile IS NOT NULL;

CREATE TABLE wsfed_entra_federation_observations (
    tenant_id UUID NOT NULL,
    domain TEXT NOT NULL,
    observation JSONB NOT NULL,
    expected_fingerprint TEXT NOT NULL,
    signing_certificate_thumbprint TEXT NOT NULL,
    next_signing_certificate_thumbprint TEXT NOT NULL DEFAULT '',
    matched BOOLEAN NOT NULL,
    differences JSONB NOT NULL DEFAULT '[]'::jsonb,
    retrieved_at TIMESTAMPTZ NOT NULL,
    checked_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, domain),
    CONSTRAINT wsfed_entra_federation_observations_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);

CREATE TABLE application_orderings (
    user_id UUID PRIMARY KEY,
    application_ids TEXT[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT application_orderings_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE application_categories (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    name TEXT NOT NULL,
    position INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CONSTRAINT application_categories_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);

CREATE TABLE api_tokens (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    jti TEXT NOT NULL,
    client_id TEXT NOT NULL,
    scopes TEXT[] NOT NULL,
    audience TEXT NOT NULL,
    dpop_jkt TEXT,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    CONSTRAINT api_tokens_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT api_tokens_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE RESTRICT,
    CONSTRAINT api_tokens_jti_key UNIQUE (jti),
    CONSTRAINT api_tokens_scopes_valid CHECK (
        scopes <@ ARRAY[
            'users:read', 'users:write',
            'groups:read', 'groups:write',
            'agents:read', 'agents:write',
            'sessions:read', 'sessions:write',
            'consents:read', 'consents:write',
            'lifecycle-workflows:read', 'lifecycle-workflows:write',
            'tenants:read', 'tenants:write',
            'settings:read', 'settings:write',
            'signing-keys:read', 'signing-keys:write',
            'audit:read',
            'applications:read', 'applications:write',
            'oauth-clients:read', 'oauth-clients:write',
            'mcp-resource-servers:read', 'mcp-resource-servers:write',
            'saml:read', 'saml:write',
            'wsfed:read', 'wsfed:write',
            'provisioning:read', 'provisioning:write',
            'connectors:read', 'connectors:write',
            'scim:users:read', 'scim:users:write',
            'scim:groups:read', 'scim:groups:write',
            'account:read', 'account:write',
            'account:mfa:write', 'account:sessions:write',
            'account:consents:write', 'account:password:write'
        ]::TEXT[]
    )
);

CREATE INDEX api_tokens_tenant_id_created_at_idx ON api_tokens (tenant_id, created_at);
CREATE INDEX api_tokens_tenant_id_jti_idx ON api_tokens (tenant_id, jti);

CREATE TABLE scim_user_refs (
    tenant_id UUID NOT NULL,
    scim_id TEXT NOT NULL,
    user_id UUID NOT NULL,
    source_token_id TEXT NOT NULL DEFAULT '',
    source_anchor TEXT NOT NULL DEFAULT '',
    delegation_connector_id TEXT NOT NULL DEFAULT '',
    delegation_external_id TEXT NOT NULL DEFAULT '',
    delegation_revision BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, scim_id),
    CONSTRAINT scim_user_refs_scim_id_length
        CHECK (char_length(scim_id) <= 64 AND octet_length(scim_id) <= 64),
    CONSTRAINT scim_user_refs_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT scim_user_refs_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX scim_user_refs_source_anchor_key ON scim_user_refs (tenant_id, source_token_id, source_anchor) WHERE source_anchor <> '';
CREATE UNIQUE INDEX scim_user_refs_delegation_key ON scim_user_refs (tenant_id, delegation_connector_id, delegation_external_id) WHERE delegation_connector_id <> '';

CREATE TABLE scim_group_refs (
    tenant_id UUID NOT NULL,
    scim_id TEXT NOT NULL,
    group_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, scim_id),
    CONSTRAINT scim_group_refs_scim_id_length
        CHECK (char_length(scim_id) <= 64 AND octet_length(scim_id) <= 64),
    CONSTRAINT scim_group_refs_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT scim_group_refs_group_id_fkey
        FOREIGN KEY (group_id) REFERENCES groups(id) ON DELETE CASCADE
);

CREATE TABLE directory_connectors (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    display_name TEXT NOT NULL,
    status TEXT NOT NULL,
    enrollment_token_hash TEXT,
    enrollment_expires_at TIMESTAMPTZ,
    public_key JSONB,
    key_id TEXT,
    encryption_public_key JSONB,
    encryption_key_id TEXT,
    delegated_authentication BOOLEAN NOT NULL DEFAULT FALSE,
    scim_source_token_id TEXT NOT NULL DEFAULT '',
    scim_upn_attribute TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    enrolled_at TIMESTAMPTZ,
    last_seen_at TIMESTAMPTZ,
    disabled_at TIMESTAMPTZ,
    revision BIGINT NOT NULL,
    accidental_deletion_count_threshold INTEGER NOT NULL DEFAULT 500 CHECK (accidental_deletion_count_threshold >= 0),
    accidental_deletion_percent_threshold INTEGER NOT NULL DEFAULT 20 CHECK (accidental_deletion_percent_threshold BETWEEN 1 AND 100),
    CONSTRAINT directory_connectors_status_valid
        CHECK (status IN ('awaiting_enrollment', 'active', 'disabled')),
    CONSTRAINT directory_connectors_display_name_length
        CHECK (char_length(display_name) BETWEEN 1 AND 200),
    CONSTRAINT directory_connectors_enrollment_token_hash_format
        CHECK (enrollment_token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT directory_connectors_key_id_length
        CHECK (char_length(key_id) <= 64 AND octet_length(key_id) <= 64),
    CONSTRAINT directory_connectors_awaiting_has_token CHECK (
        status <> 'awaiting_enrollment'
        OR (enrollment_token_hash IS NOT NULL AND enrollment_expires_at IS NOT NULL)
    ),
    CONSTRAINT directory_connectors_active_has_key CHECK (
        status <> 'active' OR (public_key IS NOT NULL AND key_id IS NOT NULL)
    ),
    CONSTRAINT directory_connectors_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);

CREATE INDEX directory_connectors_tenant_id_created_at_idx ON directory_connectors (tenant_id, created_at, id);
CREATE UNIQUE INDEX directory_connectors_scim_source_key ON directory_connectors (tenant_id, scim_source_token_id) WHERE scim_source_token_id <> '';
CREATE UNIQUE INDEX directory_connectors_enrollment_token_hash_key
    ON directory_connectors (tenant_id, enrollment_token_hash) WHERE enrollment_token_hash IS NOT NULL;

CREATE TABLE directory_user_correlations (
    tenant_id UUID NOT NULL,
    connector_id UUID NOT NULL,
    external_id TEXT NOT NULL,
    user_id UUID NOT NULL,
    last_seen_run_id UUID NOT NULL,
    ad_object_sid TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (tenant_id, connector_id, external_id),
    CONSTRAINT directory_user_correlations_external_id_length
        CHECK (char_length(external_id) BETWEEN 1 AND 256),
    CONSTRAINT directory_user_correlations_user_id_key UNIQUE (tenant_id, user_id),
    CONSTRAINT directory_user_correlations_connector_fkey
        FOREIGN KEY (connector_id) REFERENCES directory_connectors(id) ON DELETE RESTRICT,
    CONSTRAINT directory_user_correlations_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX directory_user_correlations_sid_idx ON directory_user_correlations (tenant_id, connector_id, ad_object_sid) WHERE ad_object_sid <> '';

CREATE TABLE directory_password_challenges (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    connector_id UUID NOT NULL REFERENCES directory_connectors(id) ON DELETE CASCADE,
    connector_revision BIGINT NOT NULL,
    key_id TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    encrypted_request TEXT NOT NULL,
    delivered BOOLEAN NOT NULL DEFAULT FALSE,
    result TEXT NOT NULL DEFAULT ''
);
CREATE INDEX directory_password_challenges_queue_idx ON directory_password_challenges (tenant_id, connector_id, expires_at);

CREATE TABLE directory_ingestion_runs (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    connector_id UUID NOT NULL,
    mode TEXT NOT NULL,
    status TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    batches INTEGER NOT NULL DEFAULT 0,
    items INTEGER NOT NULL DEFAULT 0,
    created INTEGER NOT NULL DEFAULT 0,
    updated INTEGER NOT NULL DEFAULT 0,
    unchanged INTEGER NOT NULL DEFAULT 0,
    deleted INTEGER NOT NULL DEFAULT 0,
    failed INTEGER NOT NULL DEFAULT 0,
    disabled INTEGER NOT NULL DEFAULT 0,
    deleted_groups INTEGER NOT NULL DEFAULT 0,
    protection JSONB,
    CONSTRAINT directory_ingestion_runs_mode_valid CHECK (mode IN ('full', 'incremental')),
    CONSTRAINT directory_ingestion_runs_status_valid CHECK (status IN ('running', 'completed', 'superseded', 'awaiting_approval', 'applying', 'discarded')),
    CONSTRAINT directory_ingestion_runs_connector_fkey
        FOREIGN KEY (connector_id) REFERENCES directory_connectors(id) ON DELETE RESTRICT
);

CREATE INDEX directory_ingestion_runs_connector_started_at_idx
    ON directory_ingestion_runs (tenant_id, connector_id, started_at DESC, id DESC);

CREATE TABLE directory_ingestion_batches (
    tenant_id UUID NOT NULL,
    run_id UUID NOT NULL,
    batch_id TEXT NOT NULL,
    digest TEXT NOT NULL,
    results JSONB NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL,
    recorded_sequence BIGINT NOT NULL GENERATED ALWAYS AS IDENTITY,
    PRIMARY KEY (run_id, batch_id),
    CONSTRAINT directory_ingestion_batches_batch_id_length CHECK (char_length(batch_id) BETWEEN 1 AND 128),
    CONSTRAINT directory_ingestion_batches_run_fkey
        FOREIGN KEY (run_id) REFERENCES directory_ingestion_runs(id) ON DELETE CASCADE
);

CREATE TABLE directory_group_correlations (
    tenant_id UUID NOT NULL,
    connector_id UUID NOT NULL,
    external_id TEXT NOT NULL,
    group_id UUID NOT NULL,
    last_seen_run_id UUID NOT NULL,
    PRIMARY KEY (tenant_id, connector_id, external_id),
    CONSTRAINT directory_group_correlations_external_id_length
        CHECK (char_length(external_id) BETWEEN 1 AND 256),
    CONSTRAINT directory_group_correlations_group_id_key UNIQUE (tenant_id, group_id),
    CONSTRAINT directory_group_correlations_connector_fkey
        FOREIGN KEY (connector_id) REFERENCES directory_connectors(id) ON DELETE RESTRICT,
    CONSTRAINT directory_group_correlations_group_id_fkey
        FOREIGN KEY (group_id) REFERENCES groups(id) ON DELETE CASCADE
);

CREATE TABLE directory_ingestion_group_members (
    tenant_id UUID NOT NULL,
    run_id UUID NOT NULL,
    group_external_id TEXT NOT NULL,
    member_external_id TEXT NOT NULL,
    PRIMARY KEY (run_id, group_external_id, member_external_id),
    CONSTRAINT directory_ingestion_group_members_run_fkey
        FOREIGN KEY (run_id) REFERENCES directory_ingestion_runs(id) ON DELETE CASCADE
);

CREATE TABLE jobs (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    kind TEXT NOT NULL,
    lane TEXT NOT NULL DEFAULT 'default' CHECK (lane IN ('latency_sensitive', 'default', 'bulk')),
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'canceled')),
    params JSONB NOT NULL,
    result JSONB,
    error TEXT,
    attempts INT NOT NULL DEFAULT 0,
    max_attempts INT NOT NULL,
    dedup_key TEXT,
    lease_owner TEXT,
    lease_expires_at TIMESTAMPTZ,
    run_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT jobs_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);

CREATE INDEX jobs_claimable_idx ON jobs (lane, run_at) WHERE status = 'queued';
CREATE INDEX jobs_lease_expiry_idx ON jobs (lane, lease_expires_at) WHERE status = 'running';

CREATE UNIQUE INDEX jobs_tenant_dedup_key_active_idx
    ON jobs (tenant_id, dedup_key)
    WHERE dedup_key IS NOT NULL AND status IN ('queued', 'running');

CREATE TABLE oauth2_logout_notifications (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    sid UUID NOT NULL,
    client_id TEXT NOT NULL,
    logout_token_jti UUID NOT NULL,
    target_uri TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('Pending', 'Delivered', 'Failed')),
    attempts BIGINT NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error TEXT,
    job_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    delivered_at TIMESTAMPTZ,
    CONSTRAINT oauth2_logout_notifications_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);

CREATE INDEX oauth2_logout_notifications_sid_idx
    ON oauth2_logout_notifications (tenant_id, sid);

CREATE TABLE audit_export_artifacts (
    id UUID PRIMARY KEY,
    job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    events INT NOT NULL CHECK (events >= 0),
    byte_size BIGINT NOT NULL CHECK (byte_size >= 0),
    sha256 TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    published BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE UNIQUE INDEX audit_export_published_job_idx ON audit_export_artifacts(job_id) WHERE published;
CREATE INDEX audit_export_expiry_idx ON audit_export_artifacts(expires_at, id);
CREATE INDEX audit_export_tenant_idx ON audit_export_artifacts(tenant_id) WHERE published;

CREATE TABLE audit_export_chunks (
    artifact_id UUID NOT NULL REFERENCES audit_export_artifacts(id) ON DELETE CASCADE,
    chunk_number INT NOT NULL CHECK (chunk_number >= 0),
    payload BYTEA NOT NULL CHECK (octet_length(payload) <= 65536),
    PRIMARY KEY (artifact_id, chunk_number)
);

CREATE TABLE csv_artifacts (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    sha256 TEXT NOT NULL CHECK (length(sha256) = 64),
    byte_size BIGINT NOT NULL CHECK (byte_size >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT csv_artifacts_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE INDEX csv_artifacts_tenant_created_idx
    ON csv_artifacts (tenant_id, created_at);

CREATE TABLE csv_artifact_chunks (
    artifact_id UUID NOT NULL,
    chunk_number INT NOT NULL CHECK (chunk_number >= 0),
    payload BYTEA NOT NULL,
    PRIMARY KEY (artifact_id, chunk_number),
    CONSTRAINT csv_artifact_chunks_artifact_id_fkey
        FOREIGN KEY (artifact_id) REFERENCES csv_artifacts(id) ON DELETE CASCADE
);

CREATE TABLE lifecycle_workflows (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    name TEXT NOT NULL,
    description TEXT,
    status TEXT NOT NULL CHECK (status IN ('draft', 'enabled', 'disabled', 'archived')),
    current_revision BIGINT NOT NULL CHECK (current_revision >= 1),
    enabled_revision BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT lifecycle_workflows_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT lifecycle_workflows_tenant_name_unique UNIQUE (tenant_id, name),
    CONSTRAINT lifecycle_workflows_enabled_revision_consistency CHECK (
        (status = 'enabled' AND enabled_revision IS NOT NULL) OR
        (status <> 'enabled' AND enabled_revision IS NULL)
    )
);

CREATE INDEX lifecycle_workflows_tenant_status_idx ON lifecycle_workflows (tenant_id, status);

CREATE TABLE lifecycle_workflow_revisions (
    workflow_id UUID NOT NULL,
    tenant_id UUID NOT NULL,
    revision BIGINT NOT NULL CHECK (revision >= 1),
    trigger JSONB NOT NULL,
    actions JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workflow_id, revision),
    CONSTRAINT lifecycle_workflow_revisions_workflow_fkey
        FOREIGN KEY (workflow_id) REFERENCES lifecycle_workflows(id) ON DELETE RESTRICT,
    CONSTRAINT lifecycle_workflow_revisions_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);

CREATE TABLE lifecycle_workflow_runs (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    workflow_id UUID NOT NULL,
    revision BIGINT NOT NULL,
    source_occurrence_id TEXT NOT NULL,
    target_user_id UUID NOT NULL,
    trigger_kind TEXT NOT NULL,
    changed_fields JSONB NOT NULL DEFAULT '[]'::jsonb,
    actions JSONB NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'partially_failed', 'failed', 'canceled')),
    job_id UUID,
    triggered_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT lifecycle_workflow_runs_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT lifecycle_workflow_runs_workflow_fkey FOREIGN KEY (workflow_id) REFERENCES lifecycle_workflows(id) ON DELETE RESTRICT,
    CONSTRAINT lifecycle_workflow_runs_target_user_fkey FOREIGN KEY (target_user_id) REFERENCES users(id) ON DELETE RESTRICT,
    CONSTRAINT lifecycle_workflow_runs_occurrence_unique UNIQUE (tenant_id, workflow_id, revision, source_occurrence_id, target_user_id)
);

CREATE INDEX lifecycle_workflow_runs_unenqueued_idx ON lifecycle_workflow_runs (triggered_at) WHERE status = 'queued' AND job_id IS NULL;

CREATE TABLE lifecycle_workflow_steps (
    run_id UUID NOT NULL,
    step_index INTEGER NOT NULL CHECK (step_index >= 0),
    action JSONB NOT NULL,
    outcome TEXT NOT NULL CHECK (outcome IN ('pending', 'changed', 'no_op', 'failed', 'canceled')),
    error_code TEXT,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, step_index),
    CONSTRAINT lifecycle_workflow_steps_run_fkey FOREIGN KEY (run_id) REFERENCES lifecycle_workflow_runs(id) ON DELETE CASCADE
);

CREATE TABLE upstream_oauth_subjects (
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'disabled', 'purged')),
    event_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, user_id),
    CONSTRAINT upstream_oauth_subjects_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE TABLE upstream_oauth_connectors (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    name TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'disabled')),
    authorization_endpoint TEXT NOT NULL,
    token_endpoint TEXT NOT NULL,
    revocation_endpoint TEXT NOT NULL DEFAULT '',
    client_id TEXT NOT NULL,
    token_endpoint_auth_method TEXT NOT NULL
        CHECK (token_endpoint_auth_method IN ('client_secret_basic', 'client_secret_post', 'none')),
    registration_method TEXT NOT NULL DEFAULT 'manual'
        CHECK (registration_method IN ('manual', 'client_id_metadata_document', 'dynamic')),
    issuer TEXT NOT NULL DEFAULT '',
    resource TEXT NOT NULL DEFAULT '',
    response_iss_required BOOLEAN NOT NULL DEFAULT FALSE,
    secret_key_version INTEGER NOT NULL,
    secret_ciphertext BYTEA NOT NULL,
    allowed_scopes JSONB NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT upstream_oauth_connectors_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT upstream_oauth_connectors_tenant_name_key UNIQUE (tenant_id, name),
    CONSTRAINT upstream_oauth_connectors_tenant_id_id_key UNIQUE (tenant_id, id)
);

CREATE TABLE upstream_oauth_connections (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    connector_id UUID NOT NULL,
    user_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'reauthorization_required')),
    granted_scopes JSONB NOT NULL,
    token_key_version INTEGER,
    access_token_ciphertext BYTEA,
    refresh_token_ciphertext BYTEA,
    expires_at TIMESTAMPTZ,
    token_version BIGINT NOT NULL DEFAULT 1,
    refresh_lease_until TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT upstream_oauth_connections_connector_fkey
        FOREIGN KEY (tenant_id, connector_id) REFERENCES upstream_oauth_connectors(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT upstream_oauth_connections_user_fkey
        FOREIGN KEY (tenant_id, user_id) REFERENCES users(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT upstream_oauth_connections_owner_key UNIQUE (tenant_id, connector_id, user_id),
    CONSTRAINT upstream_oauth_connections_tokens_check
        CHECK (status = 'active' AND access_token_ciphertext IS NOT NULL AND token_key_version IS NOT NULL
            OR status = 'reauthorization_required' AND access_token_ciphertext IS NULL
                AND refresh_token_ciphertext IS NULL AND token_key_version IS NULL)
);

CREATE INDEX upstream_oauth_connections_user_idx ON upstream_oauth_connections (tenant_id, user_id);
CREATE INDEX upstream_oauth_connections_key_version_idx ON upstream_oauth_connections (tenant_id, token_key_version);

CREATE TABLE upstream_oauth_attempts (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    connector_id UUID NOT NULL,
    user_id UUID NOT NULL,
    state_hash BYTEA NOT NULL,
    verifier_key_version INTEGER NOT NULL,
    verifier_ciphertext BYTEA NOT NULL,
    requested_scopes JSONB NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT upstream_oauth_attempts_connector_fkey
        FOREIGN KEY (tenant_id, connector_id) REFERENCES upstream_oauth_connectors(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT upstream_oauth_attempts_user_fkey
        FOREIGN KEY (tenant_id, user_id) REFERENCES users(tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT upstream_oauth_attempts_owner_key UNIQUE (tenant_id, connector_id, user_id),
    CONSTRAINT upstream_oauth_attempts_state_key UNIQUE (tenant_id, state_hash)
);

CREATE TABLE provisioning_connections (
    application_id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'disabled')),
    base_url TEXT NOT NULL,
    credential_id UUID NOT NULL,
    auth_method TEXT NOT NULL CHECK (auth_method IN ('bearer_token', 'oauth2_client_credentials')),
    credential_secret TEXT NOT NULL,
    credential_oauth2_token_url TEXT NOT NULL DEFAULT '',
    credential_oauth2_client_id TEXT NOT NULL DEFAULT '',
    credential_oauth2_scope TEXT NOT NULL DEFAULT '',
    credential_created_at TIMESTAMPTZ NOT NULL,
    credential_rotated_at TIMESTAMPTZ,
    capabilities JSONB,
    feature_flags JSONB NOT NULL,
    scope TEXT NOT NULL CHECK (scope IN ('assigned_only', 'all_users')),
    group_push JSONB,
    attribute_mappings JSONB NOT NULL DEFAULT '[]'::jsonb,
    matching JSONB NOT NULL,
    deprovision_policy JSONB NOT NULL,
    rate_limit_per_minute INT NOT NULL DEFAULT 60,
    max_attempts INT NOT NULL DEFAULT 8,
    notification_email TEXT,
    quarantine_after_consecutive_failures INT NOT NULL DEFAULT 10,
    health TEXT NOT NULL CHECK (health IN ('ok', 'degraded', 'quarantined')),
    consecutive_failure_count INT NOT NULL DEFAULT 0,
    last_full_sync_at TIMESTAMPTZ,
    quarantined_at TIMESTAMPTZ,
    quarantine_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT provisioning_connections_application_fkey
        FOREIGN KEY (application_id) REFERENCES applications(id) ON DELETE CASCADE,
    CONSTRAINT provisioning_connections_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT provisioning_connections_quarantine_check
        CHECK ((health = 'quarantined' AND quarantined_at IS NOT NULL) OR (health <> 'quarantined' AND quarantined_at IS NULL)),
    CONSTRAINT provisioning_connections_quarantine_reason_length
        CHECK (quarantine_reason IS NULL OR char_length(quarantine_reason) <= 500),
    CONSTRAINT provisioning_connections_oauth2_credential_check
        CHECK (auth_method <> 'oauth2_client_credentials' OR status <> 'active'
               OR (credential_oauth2_token_url <> '' AND credential_oauth2_client_id <> ''))
);

CREATE TABLE provisioning_remote_links (
    connection_id UUID NOT NULL,
    tenant_id UUID NOT NULL,
    source_type TEXT NOT NULL CHECK (source_type IN ('user', 'group')),
    source_id UUID NOT NULL,
    remote_id TEXT NOT NULL,
    external_id TEXT NOT NULL,
    etag TEXT,
    active BOOLEAN NOT NULL DEFAULT true,
    last_synced_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (connection_id, source_type, source_id),
    CONSTRAINT provisioning_remote_links_connection_fkey
        FOREIGN KEY (connection_id) REFERENCES provisioning_connections(application_id) ON DELETE CASCADE
);

CREATE TABLE provisioning_tasks (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    connection_id UUID NOT NULL,
    source_type TEXT NOT NULL CHECK (source_type IN ('user', 'group')),
    source_id UUID NOT NULL,
    source_version BIGINT NOT NULL CHECK (source_version >= 1),
    operation TEXT NOT NULL CHECK (operation IN ('create', 'update', 'deactivate', 'delete', 'membership_add', 'membership_remove')),
    status TEXT NOT NULL CHECK (status IN ('pending', 'in_flight', 'succeeded', 'dead_letter')),
    job_id UUID,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    CONSTRAINT provisioning_tasks_connection_fkey
        FOREIGN KEY (connection_id) REFERENCES provisioning_connections(application_id) ON DELETE CASCADE,
    CONSTRAINT provisioning_tasks_idempotency_unique
        UNIQUE (tenant_id, connection_id, source_type, source_id, source_version)
);

CREATE INDEX provisioning_tasks_unenqueued_idx ON provisioning_tasks (created_at, id) WHERE status = 'pending';
CREATE INDEX provisioning_tasks_connection_idx ON provisioning_tasks (connection_id, created_at DESC, id DESC);

CREATE TABLE provisioning_scheduled_deprovisions (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    connection_id UUID NOT NULL,
    user_id UUID NOT NULL,
    source_version BIGINT NOT NULL CHECK (source_version >= 1),
    due_at TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('scheduled', 'materialized', 'cancelled')),
    task_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT provisioning_scheduled_deprovisions_connection_fkey
        FOREIGN KEY (connection_id) REFERENCES provisioning_connections(application_id) ON DELETE CASCADE,
    CONSTRAINT provisioning_scheduled_deprovisions_task_consistent
        CHECK ((status = 'materialized' AND task_id IS NOT NULL) OR (status <> 'materialized' AND task_id IS NULL))
);

CREATE UNIQUE INDEX provisioning_scheduled_deprovisions_active_unique
    ON provisioning_scheduled_deprovisions (tenant_id, connection_id, user_id) WHERE status = 'scheduled';
CREATE INDEX provisioning_scheduled_deprovisions_due_idx
    ON provisioning_scheduled_deprovisions (due_at) WHERE status = 'scheduled';

CREATE TABLE provisioning_full_resyncs (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    connection_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('running', 'completed')),
    total_tasks INTEGER NOT NULL CHECK (total_tasks >= 0),
    succeeded_count INTEGER NOT NULL DEFAULT 0 CHECK (succeeded_count >= 0),
    failed_count INTEGER NOT NULL DEFAULT 0 CHECK (failed_count >= 0),
    started_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    CONSTRAINT provisioning_full_resyncs_connection_fkey
        FOREIGN KEY (connection_id) REFERENCES provisioning_connections(application_id) ON DELETE CASCADE,
    CONSTRAINT provisioning_full_resyncs_completed_consistent
        CHECK ((status = 'completed' AND completed_at IS NOT NULL) OR (status <> 'completed' AND completed_at IS NULL))
);

CREATE TABLE provisioning_full_resync_tasks (
    task_id UUID PRIMARY KEY,
    full_resync_id UUID NOT NULL,
    CONSTRAINT provisioning_full_resync_tasks_task_fkey
        FOREIGN KEY (task_id) REFERENCES provisioning_tasks(id) ON DELETE CASCADE,
    CONSTRAINT provisioning_full_resync_tasks_resync_fkey
        FOREIGN KEY (full_resync_id) REFERENCES provisioning_full_resyncs(id) ON DELETE CASCADE
);

CREATE INDEX provisioning_full_resync_tasks_resync_idx ON provisioning_full_resync_tasks (full_resync_id);

CREATE TABLE oauth2_authorization_requests (
    id TEXT PRIMARY KEY,
    tenant_id UUID NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT oauth2_authorization_requests_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);
CREATE INDEX oauth2_authorization_requests_expires_at_idx
    ON oauth2_authorization_requests (expires_at);

CREATE TABLE oauth2_authorization_codes (
    code TEXT PRIMARY KEY,
    tenant_id UUID NOT NULL,
    state TEXT NOT NULL,
    redeemed_at TIMESTAMPTZ,
    issued_family_id TEXT,
    issued_access_jti TEXT,
    expires_at TIMESTAMPTZ NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT oauth2_authorization_codes_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);
CREATE INDEX oauth2_authorization_codes_expires_at_idx
    ON oauth2_authorization_codes (expires_at);

CREATE TABLE oauth2_par_requests (
    request_uri TEXT PRIMARY KEY,
    tenant_id UUID NOT NULL,
    used BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT oauth2_par_requests_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);
CREATE INDEX oauth2_par_requests_expires_at_idx
    ON oauth2_par_requests (expires_at);

CREATE TABLE oauth2_device_codes (
    device_code_hash TEXT PRIMARY KEY,
    tenant_id UUID NOT NULL,
    user_code TEXT NOT NULL,
    user_id UUID,
    state TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT oauth2_device_codes_user_code_unique UNIQUE (tenant_id, user_code),
    CONSTRAINT oauth2_device_codes_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT oauth2_device_codes_user_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX oauth2_device_codes_expires_at_idx
    ON oauth2_device_codes (expires_at);
CREATE INDEX oauth2_device_codes_user_idx
    ON oauth2_device_codes (tenant_id, user_id) WHERE user_id IS NOT NULL;

CREATE TABLE oauth2_approval_requests (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    auth_req_id_hash TEXT UNIQUE,
    client_id TEXT NOT NULL,
    user_id UUID NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('pending', 'approved', 'denied', 'expired', 'consumed')),
    interval_seconds INTEGER CHECK (interval_seconds > 0),
    last_polled_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT oauth2_approval_requests_tenant_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT oauth2_approval_requests_client_fkey FOREIGN KEY (tenant_id, client_id) REFERENCES oauth2_clients(tenant_id, client_id) ON DELETE CASCADE,
    CONSTRAINT oauth2_approval_requests_user_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX oauth2_approval_requests_pending_user_idx
    ON oauth2_approval_requests (tenant_id, user_id, created_at) WHERE state = 'pending';
CREATE INDEX oauth2_approval_requests_expires_at_idx ON oauth2_approval_requests (expires_at);

CREATE TABLE oauth2_replay_jtis (
    tenant_id UUID NOT NULL,
    kind TEXT NOT NULL,
    jti TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, kind, jti),
    CONSTRAINT oauth2_replay_jtis_jti_length
        CHECK (char_length(jti) <= 256 AND octet_length(jti) <= 256),
    CONSTRAINT oauth2_replay_jtis_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);
CREATE INDEX oauth2_replay_jtis_expires_at_idx
    ON oauth2_replay_jtis (expires_at);

CREATE TABLE oauth2_token_exchange_grants (
    tenant_id UUID NOT NULL,
    grant_hash TEXT NOT NULL,
    client_id TEXT NOT NULL,
    subject_token_id TEXT NOT NULL,
    resource TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, grant_hash),
    CONSTRAINT oauth2_token_exchange_grants_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);
CREATE INDEX oauth2_token_exchange_grants_expires_at_idx
    ON oauth2_token_exchange_grants (expires_at);

CREATE TABLE oauth2_access_token_denylist (
    tenant_id UUID NOT NULL,
    jti TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, jti),
    CONSTRAINT oauth2_access_token_denylist_jti_length
        CHECK (char_length(jti) <= 64 AND octet_length(jti) <= 64),
    CONSTRAINT oauth2_access_token_denylist_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);
CREATE INDEX oauth2_access_token_denylist_expires_at_idx
    ON oauth2_access_token_denylist (expires_at);

CREATE TABLE webauthn_sessions (
    tenant_id UUID NOT NULL,
    session_key TEXT NOT NULL,
    data JSONB NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, session_key),
    CONSTRAINT webauthn_sessions_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);
CREATE INDEX webauthn_sessions_expires_at_idx
    ON webauthn_sessions (expires_at);

CREATE TABLE login_throttle_counters (
    tenant_id UUID NOT NULL,
    kind TEXT NOT NULL,
    identifier_hash TEXT NOT NULL,
    failures INTEGER NOT NULL DEFAULT 0,
    window_expires_at TIMESTAMPTZ NOT NULL,
    locked_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, kind, identifier_hash),
    CONSTRAINT login_throttle_counters_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
) WITH (fillfactor = 80);
CREATE INDEX login_throttle_counters_gc_idx
    ON login_throttle_counters (window_expires_at);

CREATE TABLE endpoint_rate_limit_counters (
    tenant_id UUID NOT NULL,
    policy_id TEXT NOT NULL,
    key_hash TEXT NOT NULL,
    count INTEGER NOT NULL DEFAULT 0,
    window_expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, policy_id, key_hash),
    CONSTRAINT endpoint_rate_limit_counters_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
) WITH (fillfactor = 80);
CREATE INDEX endpoint_rate_limit_counters_gc_idx
    ON endpoint_rate_limit_counters (window_expires_at);

CREATE TABLE saml_authnrequest_replays (
    tenant_id UUID NOT NULL,
    entity_id TEXT NOT NULL,
    request_id TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, entity_id, request_id),
    CONSTRAINT saml_authnrequest_replays_entity_id_length
        CHECK (char_length(entity_id) <= 2048 AND octet_length(entity_id) <= 2048),
    CONSTRAINT saml_authnrequest_replays_request_id_length
        CHECK (char_length(request_id) <= 256 AND octet_length(request_id) <= 256),
    CONSTRAINT saml_authnrequest_replays_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);
CREATE INDEX saml_authnrequest_replays_expires_at_idx
    ON saml_authnrequest_replays (expires_at);

CREATE TABLE agent_revocation_epochs (
    agent_id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    epoch TIMESTAMPTZ NOT NULL,
    reason TEXT NOT NULL
        CHECK (reason IN (
            'agent_credential_unbound', 'agent_deleted', 'agent_disabled', 'agent_killed',
            'inbound_security_event', 'manual_admin', 'owner_deleted', 'owner_disabled'
        )),
    advanced_at TIMESTAMPTZ NOT NULL,
    source_event_id TEXT,
    CONSTRAINT agent_revocation_epochs_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);

CREATE TABLE user_revocation_epochs (
    user_id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    epoch TIMESTAMPTZ NOT NULL,
    reason TEXT NOT NULL
        CHECK (reason IN (
            'authenticator_changed', 'inbound_security_event', 'password_changed',
            'refresh_token_reuse', 'session_revoked', 'user_disabled', 'user_soft_deleted'
        )),
    advanced_at TIMESTAMPTZ NOT NULL,
    source_event_id TEXT,
    CONSTRAINT user_revocation_epochs_user_fkey
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT user_revocation_epochs_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);

CREATE TABLE ssf_streams (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    direction TEXT NOT NULL CHECK (direction IN ('receive', 'transmit')),
    event_types JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'enabled' CHECK (status IN ('enabled', 'paused', 'disabled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    audit_event_types TEXT[] NOT NULL DEFAULT '{}',
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    first_failure_at TIMESTAMPTZ,
    status_changed_by TEXT CHECK (status_changed_by IN ('admin', 'receiver', 'system')),
    status_reason TEXT NOT NULL DEFAULT '',
    client_id TEXT,
    events_requested TEXT[] NOT NULL DEFAULT '{}',
    description TEXT NOT NULL DEFAULT '',
    last_verification_at TIMESTAMPTZ,
    CONSTRAINT ssf_streams_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);
CREATE INDEX ssf_streams_tenant_idx ON ssf_streams (tenant_id);
CREATE UNIQUE INDEX ssf_streams_client_key ON ssf_streams (tenant_id, client_id)
    WHERE client_id IS NOT NULL;

CREATE TABLE ssf_transmitter_configs (
    stream_id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    delivery_endpoint TEXT NOT NULL,
    audience TEXT NOT NULL,
    delivery_authorization TEXT,
    max_delivery_attempts INTEGER NOT NULL DEFAULT 8,
    CONSTRAINT ssf_transmitter_configs_stream_fkey
        FOREIGN KEY (stream_id) REFERENCES ssf_streams(id) ON DELETE CASCADE,
    CONSTRAINT ssf_transmitter_configs_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT
);

CREATE TABLE ssf_receiver_configs (
    stream_id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    trusted_issuer TEXT NOT NULL,
    jwks_uri TEXT,
    jwks JSONB,
    accepted_audiences JSONB NOT NULL,
    CONSTRAINT ssf_receiver_configs_stream_fkey
        FOREIGN KEY (stream_id) REFERENCES ssf_streams(id) ON DELETE CASCADE,
    CONSTRAINT ssf_receiver_configs_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT ssf_receiver_configs_jwks_source_chk
        CHECK (jwks_uri IS NOT NULL OR jwks IS NOT NULL)
);

CREATE TABLE security_event_deliveries (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    stream_id UUID NOT NULL,
    set_jti TEXT NOT NULL,
    set_payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'delivered', 'failed', 'dead_letter')),
    attempt_count INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    delivered_at TIMESTAMPTZ,
    audit_event JSONB,
    CONSTRAINT security_event_deliveries_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT security_event_deliveries_stream_fkey
        FOREIGN KEY (stream_id) REFERENCES ssf_streams(id) ON DELETE CASCADE
);
CREATE INDEX security_event_deliveries_stream_idx
    ON security_event_deliveries (stream_id);
CREATE INDEX security_event_deliveries_due_idx
    ON security_event_deliveries (status, next_attempt_at)
    WHERE status IN ('pending', 'failed');

CREATE INDEX security_event_deliveries_created_idx
    ON security_event_deliveries (created_at);

CREATE TABLE received_security_events (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    stream_id UUID NOT NULL,
    set_jti TEXT NOT NULL,
    event_type TEXT NOT NULL,
    subject JSONB,
    verification_result TEXT NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    reflected_at TIMESTAMPTZ,
    CONSTRAINT received_security_events_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT received_security_events_stream_fkey
        FOREIGN KEY (stream_id) REFERENCES ssf_streams(id) ON DELETE CASCADE,
    CONSTRAINT received_security_events_stream_jti_key
        UNIQUE (stream_id, set_jti)
);

CREATE TABLE authorization_relation_tuples (
    tenant_id UUID NOT NULL,
    resource_type TEXT NOT NULL
        CHECK (resource_type ~ '^[a-z][a-z0-9_]*$' AND char_length(resource_type) <= 64),
    resource_id TEXT NOT NULL
        CHECK (char_length(resource_id) BETWEEN 1 AND 256),
    relation TEXT NOT NULL
        CHECK (relation ~ '^[a-z][a-z0-9_]*$' AND char_length(relation) <= 64),
    subject_type TEXT NOT NULL
        CHECK (subject_type ~ '^[a-z][a-z0-9_]*$' AND char_length(subject_type) <= 64),
    subject_id TEXT NOT NULL
        CHECK (char_length(subject_id) BETWEEN 1 AND 256),
    subject_relation TEXT NOT NULL DEFAULT ''
        CHECK (subject_relation = '' OR (subject_relation ~ '^[a-z][a-z0-9_]*$' AND char_length(subject_relation) <= 64)),
    scopes TEXT[] CHECK (cardinality(scopes) BETWEEN 1 AND 100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT authorization_relation_tuples_pkey
        PRIMARY KEY (tenant_id, resource_type, resource_id, relation, subject_type, subject_id, subject_relation),
    CONSTRAINT authorization_relation_tuples_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE INDEX authorization_relation_tuples_subject_idx
    ON authorization_relation_tuples (tenant_id, subject_type, subject_id, subject_relation, resource_type);

CREATE TABLE authorization_write_versions (
    tenant_id UUID PRIMARY KEY,
    version BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT authorization_write_versions_tenant_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE
);

CREATE TABLE access_review_plans (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL,
    next_start_at TIMESTAMPTZ,
    data JSONB NOT NULL,
    UNIQUE (tenant_id, id)
);
CREATE INDEX access_review_plans_due_idx ON access_review_plans (next_start_at) WHERE enabled;

CREATE TABLE access_reviews (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    plan_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('open', 'applying', 'completed')),
    started_at TIMESTAMPTZ NOT NULL,
    data JSONB NOT NULL,
    FOREIGN KEY (tenant_id, plan_id) REFERENCES access_review_plans(tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX access_reviews_plan_idx ON access_reviews (tenant_id, plan_id, started_at DESC);
CREATE INDEX access_reviews_active_idx ON access_reviews (status) WHERE status <> 'completed';
