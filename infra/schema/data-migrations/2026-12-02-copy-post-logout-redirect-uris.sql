-- スキーマ適用後、新しい API の起動前に実行する。
-- 旧版はログアウトの戻り先を redirect_uris と照合していたので、その値を post_logout_redirect_uris へ一度だけ複製する。
-- 新しい版は常に配列を書くため、NULL の行だけが旧版の行である。再実行しても新しい登録の許可を広げない。
-- 旧版へ戻すと redirect_uris との照合に戻るだけで、この列は読まれない。後退にこの移行を戻す手順は要らない。
UPDATE oauth2_clients
SET post_logout_redirect_uris = redirect_uris
WHERE post_logout_redirect_uris IS NULL;
