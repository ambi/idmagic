-- name: HasSecondFactor :one
-- 復旧コードは、単独の第二要素として数えない。
SELECT (
    EXISTS (SELECT 1 FROM mfa_factors f WHERE f.user_id = @user_id AND f.type = 'totp')
    OR EXISTS (SELECT 1 FROM webauthn_credentials c WHERE c.user_id = @user_id)
)::boolean AS enrolled;
