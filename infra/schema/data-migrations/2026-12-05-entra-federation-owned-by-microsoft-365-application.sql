-- スキーマ適用の前、旧版の API を止めた後に実行する。
-- 新しいスキーマは Entra の連携をアプリで区別し（主キーに entra_application_key）、連携に application_id と
-- entra_profile.entra_tenant_id を求める。旧版はテナントに Entra の RP を一つだけ持ち、アプリを持たないことがある。
--
-- 1. アプリのない Entra の RP に、旧版の Microsoft 365 の登録と同じ値のアプリを作って関連付け、テナントの
--    アプリの使用量に数える。割り当ては作らないので、管理者が割り当てるまで、そのアプリのエンドポイントからの
--    サインインは拒否される。
-- 2. 連携の Entra のテナント ID を、テナント ID を持つ最初のドメインの組から写す。どの組も持たなければ止める。
--    そのときは、Entra のテナント ID を管理者に確かめて entra_profile.domains[*].entra_tenant_id へ書いてから
--    再実行する。
--
-- 再実行できる。アプリを作るのは application_id のない行だけで、テナント ID を写すのは持たない行だけである。
-- 旧版へ戻すにはスキーマを戻す。作ったアプリと写した値は旧版も読めるので、この移行を戻す手順は要らない。
-- ただし、新しい版で同じテナントに二つ目の Microsoft 365 のアプリを作った後は、旧版の主キーに戻せない。
-- Entra に登録するエンドポイントはアプリごとの URI に変わる。移行の後、ドメインごとに Graph の構成を更新する
-- まで、Entra は旧版の共通のエンドポイントへ送り、それは拒否される。
BEGIN;

CREATE TEMPORARY TABLE entra_federation_applications ON COMMIT DROP AS
SELECT tenant_id, wtrealm, gen_random_uuid() AS application_id
FROM wsfed_relying_parties
WHERE entra_profile IS NOT NULL AND application_id IS NULL;

INSERT INTO applications (tenant_id, id, name, kind, status, protocol_type, launch_url, created_at, updated_at)
SELECT tenant_id, application_id, 'Microsoft 365', 'federated', 'active', 'wsfed', 'https://www.microsoft365.com/', now(), now()
FROM entra_federation_applications;

-- 作ったアプリをテナントのアプリの使用量に数える。上限は確かめない。既存の連携を止めないためである。
INSERT INTO tenant_usages (tenant_id, applications)
SELECT tenant_id, count(*) FROM entra_federation_applications GROUP BY tenant_id
ON CONFLICT (tenant_id) DO UPDATE SET applications = tenant_usages.applications + EXCLUDED.applications;

UPDATE wsfed_relying_parties rp
SET application_id = created.application_id, updated_at = now()
FROM entra_federation_applications created
WHERE rp.tenant_id = created.tenant_id AND rp.wtrealm = created.wtrealm AND rp.entra_profile IS NOT NULL;

UPDATE wsfed_relying_parties
SET entra_profile = jsonb_set(entra_profile, '{entra_tenant_id}', to_jsonb(lower((
    SELECT d->>'entra_tenant_id'
    FROM jsonb_array_elements(entra_profile->'domains') WITH ORDINALITY AS pair(d, position)
    WHERE coalesce(d->>'entra_tenant_id', '') <> ''
    ORDER BY position
    LIMIT 1
))))
WHERE entra_profile IS NOT NULL
  AND coalesce(entra_profile->>'entra_tenant_id', '') = ''
  AND EXISTS (
    SELECT 1 FROM jsonb_array_elements(entra_profile->'domains') AS d
    WHERE coalesce(d->>'entra_tenant_id', '') <> ''
  );

DO $$
DECLARE
  missing TEXT;
BEGIN
  SELECT string_agg(tenant_id::text, ', ') INTO missing
  FROM wsfed_relying_parties
  WHERE entra_profile IS NOT NULL AND coalesce(entra_profile->>'entra_tenant_id', '') = '';
  IF missing IS NOT NULL THEN
    RAISE EXCEPTION 'Entra federation without an Entra tenant ID in tenants: %', missing
      USING HINT = 'Set entra_profile.domains[*].entra_tenant_id for these tenants and run this migration again.';
  END IF;
END $$;

COMMIT;
