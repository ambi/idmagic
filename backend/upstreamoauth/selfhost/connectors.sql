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
    CONSTRAINT upstream_oauth_connectors_tenant_name_key UNIQUE (tenant_id, name),
    CONSTRAINT upstream_oauth_connectors_tenant_id_id_key UNIQUE (tenant_id, id)
);

ALTER TABLE upstream_oauth_connections ADD CONSTRAINT upstream_oauth_connections_connector_fkey
    FOREIGN KEY (tenant_id, connector_id) REFERENCES upstream_oauth_connectors(tenant_id, id) ON DELETE CASCADE;

ALTER TABLE upstream_oauth_attempts ADD CONSTRAINT upstream_oauth_attempts_connector_fkey
    FOREIGN KEY (tenant_id, connector_id) REFERENCES upstream_oauth_connectors(tenant_id, id) ON DELETE CASCADE;
