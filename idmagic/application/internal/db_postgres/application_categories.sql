-- name: ListApplicationCategoriesByTenant :many
SELECT tenant_id, id, name, position, created_at, updated_at
FROM application_categories
WHERE tenant_id = $1
ORDER BY position, name;

-- name: GetApplicationCategoryByID :one
SELECT tenant_id, id, name, position, created_at, updated_at
FROM application_categories
WHERE tenant_id = $1 AND id = $2;

-- name: CreateApplicationCategory :exec
INSERT INTO application_categories (tenant_id, id, name, position, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: LockApplicationCategory :one
SELECT * FROM application_categories WHERE tenant_id = $1 AND id = $2 FOR UPDATE;

-- name: UpdateApplicationCategory :exec
UPDATE application_categories SET name = @name, position = @position, updated_at = @updated_at
WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteApplicationCategory :exec
DELETE FROM application_categories WHERE tenant_id = $1 AND id = $2;
