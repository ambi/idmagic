CREATE TABLE upstream_oauth_subjects (
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'disabled', 'purged')),
    event_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, user_id)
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
    CONSTRAINT upstream_oauth_attempts_owner_key UNIQUE (tenant_id, connector_id, user_id),
    CONSTRAINT upstream_oauth_attempts_state_key UNIQUE (tenant_id, state_hash)
);
