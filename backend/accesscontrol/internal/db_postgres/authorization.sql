-- name: ListRelationTupleSubjects :many
SELECT subject_type,subject_id,subject_relation
FROM authorization_relation_tuples
WHERE tenant_id=$1 AND resource_type=$2 AND resource_id=$3 AND relation=$4
ORDER BY subject_type,subject_id,subject_relation;

-- name: ListRelationTuples :many
-- 一覧の並びは主キーと同じ構成要素順。基準点の 6 項目が揃っているときだけ、
-- その行より後ろのページを読む (基準点のない要求は先頭から)。
SELECT resource_type,resource_id,relation,subject_type,subject_id,subject_relation
FROM authorization_relation_tuples
WHERE tenant_id=$1
  AND ($2 = '' OR resource_type=$2)
  AND ($3 = '' OR resource_id=$3)
  AND ($4 = '' OR relation=$4)
  AND ($5 = '' OR subject_type=$5)
  AND ($6 = '' OR subject_id=$6)
  AND (sqlc.narg(after_resource_type)::text IS NULL
    OR (resource_type,resource_id,relation,subject_type,subject_id,subject_relation)
      > (sqlc.narg(after_resource_type)::text, sqlc.narg(after_resource_id)::text,
         sqlc.narg(after_relation)::text, sqlc.narg(after_subject_type)::text,
         sqlc.narg(after_subject_id)::text, sqlc.narg(after_subject_relation)::text))
ORDER BY resource_type,resource_id,relation,subject_type,subject_id,subject_relation
LIMIT $7;

-- name: ListRelationTuplesBefore :many
-- 前のページは基準点より小さい側を降順で先読みし、呼び出し側が昇順へ戻す。
SELECT resource_type,resource_id,relation,subject_type,subject_id,subject_relation
FROM authorization_relation_tuples
WHERE tenant_id=$1
  AND ($2 = '' OR resource_type=$2)
  AND ($3 = '' OR resource_id=$3)
  AND ($4 = '' OR relation=$4)
  AND ($5 = '' OR subject_type=$5)
  AND ($6 = '' OR subject_id=$6)
  AND (sqlc.narg(before_resource_type)::text IS NULL
    OR (resource_type,resource_id,relation,subject_type,subject_id,subject_relation)
      < (sqlc.narg(before_resource_type)::text, sqlc.narg(before_resource_id)::text,
         sqlc.narg(before_relation)::text, sqlc.narg(before_subject_type)::text,
         sqlc.narg(before_subject_id)::text, sqlc.narg(before_subject_relation)::text))
ORDER BY resource_type DESC,resource_id DESC,relation DESC,subject_type DESC,subject_id DESC,subject_relation DESC
LIMIT $7;

-- name: ListRelationTupleResourceIDs :many
SELECT DISTINCT resource_id
FROM authorization_relation_tuples
WHERE tenant_id=$1 AND resource_type=$2
ORDER BY resource_id
LIMIT $3;

-- name: InsertRelationTuple :execrows
INSERT INTO authorization_relation_tuples
 (tenant_id,resource_type,resource_id,relation,subject_type,subject_id,subject_relation)
VALUES ($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT DO NOTHING;

-- name: DeleteRelationTuple :execrows
DELETE FROM authorization_relation_tuples
WHERE tenant_id=$1 AND resource_type=$2 AND resource_id=$3 AND relation=$4
  AND subject_type=$5 AND subject_id=$6 AND subject_relation=$7;

-- name: DeleteRelationTuplesForObject :execrows
DELETE FROM authorization_relation_tuples
WHERE tenant_id=$1
  AND ((resource_type=$2 AND resource_id=$3) OR (subject_type=$2 AND subject_id=$3));

-- name: GetAuthorizationWriteVersion :one
SELECT version FROM authorization_write_versions WHERE tenant_id=$1;

-- name: BumpAuthorizationWriteVersion :one
INSERT INTO authorization_write_versions (tenant_id,version,updated_at)
VALUES ($1,1,now())
ON CONFLICT (tenant_id) DO UPDATE
 SET version=authorization_write_versions.version+1,updated_at=now()
RETURNING version;

-- name: InsertAuthorizationModel :one
-- 最新が expected_version のときだけ次のバージョンを挿入する。条件に合わなければ行を返さない。
-- 同時に同じ条件を通った挿入は (tenant_id, version) の一意制約で一つだけが残る。
INSERT INTO authorization_models (id,tenant_id,version,definition,created_at)
SELECT sqlc.arg(id), sqlc.arg(tenant_id), sqlc.arg(expected_version)::int + 1,
       sqlc.arg(definition), sqlc.arg(created_at)
WHERE (SELECT COALESCE(MAX(version),0) FROM authorization_models WHERE tenant_id=sqlc.arg(tenant_id))
      = sqlc.arg(expected_version)::int
RETURNING id,tenant_id,version,definition,created_at;

-- name: GetLatestAuthorizationModel :one
SELECT id,tenant_id,version,definition,created_at
FROM authorization_models WHERE tenant_id=$1 ORDER BY version DESC LIMIT 1;

-- name: GetAuthorizationModelByVersion :one
SELECT id,tenant_id,version,definition,created_at
FROM authorization_models WHERE tenant_id=$1 AND version=$2;
