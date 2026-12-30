-- name: ListApplicationsByTenant :many
SELECT tenant_id, id, name, kind, status, protocol_type, icon_url, icon_object_key, launch_url, category_ids, created_at, updated_at
FROM applications
WHERE tenant_id = $1
ORDER BY name;

-- name: ListApplicationsByTenantPage :many
-- First page of ListAdminApplications keyset pagination:
-- stable sort by (name, id) so admins see the pre-existing alphabetical
-- order. id is a load-bearing tie-break since application names aren't
-- unique per tenant.
SELECT tenant_id, id, name, kind, status, protocol_type, icon_url, icon_object_key, launch_url, category_ids, created_at, updated_at
FROM applications
WHERE tenant_id = $1
ORDER BY name, id
LIMIT sqlc.arg(page_limit);

-- name: ListApplicationsByTenantPageBefore :many
SELECT tenant_id, id, name, kind, status, protocol_type, icon_url, icon_object_key, launch_url, category_ids, created_at, updated_at
FROM applications
WHERE tenant_id = $1
  AND (name, id) < (sqlc.arg(before_name)::text, sqlc.arg(before_id)::uuid)
ORDER BY name DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: ListApplicationsByTenantPageAfter :many
-- Continuation page: resumes strictly after the (name, id) keyset of the
-- last row the caller saw.
SELECT tenant_id, id, name, kind, status, protocol_type, icon_url, icon_object_key, launch_url, category_ids, created_at, updated_at
FROM applications
WHERE tenant_id = $1
  AND (name, id) > (sqlc.arg(after_name)::text, sqlc.arg(after_id)::uuid)
ORDER BY name, id
LIMIT sqlc.arg(page_limit);

-- name: ListApplicationsByTenantPageEnd :many
SELECT tenant_id, id, name, kind, status, protocol_type, icon_url, icon_object_key, launch_url, category_ids, created_at, updated_at
FROM applications
WHERE tenant_id = $1
ORDER BY name DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: CountApplicationsByTenant :one
SELECT count(*) FROM applications WHERE tenant_id=$1;

-- name: GetApplicationByID :one
SELECT tenant_id, id, name, kind, status, protocol_type, icon_url, icon_object_key, launch_url, category_ids, created_at, updated_at
FROM applications
WHERE tenant_id = $1 AND id = $2;

-- name: CreateApplication :exec
INSERT INTO applications (tenant_id, id, name, kind, status, protocol_type, icon_url, icon_object_key, launch_url, category_ids, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: UpdateApplication :exec
-- kind と protocol_type は作成の後に変えない。
UPDATE applications SET name = @name, status = @status, icon_url = @icon_url, icon_object_key = @icon_object_key,
  launch_url = @launch_url, category_ids = @category_ids, updated_at = @updated_at
WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetApplicationProtocolKey :one
SELECT COALESCE(c.client_id, s.entity_id, w.wtrealm, '')::text AS protocol_key
FROM applications a
LEFT JOIN oauth2_clients c ON c.application_id = a.id
LEFT JOIN saml_service_providers s ON s.application_id = a.id
LEFT JOIN wsfed_relying_parties w ON w.application_id = a.id
WHERE a.tenant_id = $1 AND a.id = $2;

-- name: FindApplicationByProtocol :one
SELECT a.tenant_id, a.id, a.name, a.kind, a.status, a.protocol_type,
       a.icon_url, a.icon_object_key, a.launch_url, a.category_ids, a.created_at, a.updated_at
FROM applications a
LEFT JOIN oauth2_clients c ON c.application_id = a.id
LEFT JOIN saml_service_providers s ON s.application_id = a.id
LEFT JOIN wsfed_relying_parties w ON w.application_id = a.id
WHERE a.tenant_id = $1
  AND a.protocol_type = $2
  AND (
    ($2 = 'oidc' AND c.client_id = $3)
    OR ($2 = 'saml' AND s.entity_id = $3)
    OR ($2 = 'wsfed' AND w.wtrealm = $3)
  );

-- name: DeleteApplication :exec
DELETE FROM applications WHERE tenant_id = $1 AND id = $2;

-- name: LockApplicationForDeletion :one
SELECT id FROM applications WHERE tenant_id = $1 AND id = $2 FOR UPDATE;

-- name: RemoveApplicationCategory :exec
UPDATE applications SET category_ids = array_remove(category_ids, $2), updated_at = now()
WHERE tenant_id = $1 AND $2 = ANY(category_ids);
