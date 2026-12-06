---
status: completed
---

# SCIM の path を省いた PATCH で、今と同じ値の id を含む value を受け付ける

`RFC7644-PATCH-PATH-OPTIONAL` と `PatchScimUser`、`PatchScimGroup` の説明を変え、User と Group の path を省いた `add` と `replace` で、`value` の `id` が URL の `{id}` と大文字と小文字を含めて一致する文字列なら、変更のない項目として無視して残りのメンバーを適用するようにした。
これで Okta が Group の名前を変える要求（`rename-group-patch`）が通り、記録の再生の除外から外した。
一致しない `id`（大文字と小文字だけの違い、前後の空白、文字列でない値を含む）と、`path` に名指した `id` は今のまま 400 の `mutability` で拒否する。
一致する `id` だけを持つ操作は、`value` が空でないので `invalidValue` にせず、何も変えない操作として受け付ける。
