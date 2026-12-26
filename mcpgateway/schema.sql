CREATE TABLE mcp_gateway_settings (
    tenant_id UUID PRIMARY KEY,
    version BIGINT NOT NULL CHECK (version > 0),
    document JSONB NOT NULL,
    updated_by TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE mcp_gateway_subjects (
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    subject TEXT NOT NULL,
    PRIMARY KEY (tenant_id, user_id)
);
