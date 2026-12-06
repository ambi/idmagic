---
status: completed
---

# SCIM 複合 value フィルタ (bracket 構文) を LIST filter と PATCH path の両方に対応する

RFC 7644 の valuePath を `RFC7644-VALUE-PATH`（partial）として追加し、LIST の `filter` の User の `emails[...]` と Group の `members[...]`、PATCH の `path` の User の `emails[...]`（副属性 value、type、primary を後に置ける add、replace、remove）と Group の `members[...]` の remove を受け付けるようにした。
REQ-SOURCING-001、004、006 と、TypeSpec の ListScimUsers、ListScimGroups、PatchScimUser、PatchScimGroup の説明を同じ範囲に合わせた。
Entra ID の `emails[type eq "work"].value` の Replace と Okta の `members[value eq "..."]` の remove を、記録の再生で受け入れの検査にした。

一致する要素のない add と replace は、RFC の noTarget ではなく、角括弧の中が eq を and でつないだ条件なら要素を作って適用する（Entra ID の期待に合わせ、利用者が選んだ）。それ以外の条件は noTarget、一致のない remove は成功する。
IdMagic はメールアドレスを一つだけ保存するので、emails の PATCH は返す一要素の列に適用してから同じ順位で射影し直し、home の要素の作成は primary の既存の要素を変えない。
`members.value` は RFC 7643 §8.7.1 のスキーマと /Schemas の広告に合わせて大文字と小文字を区別しない。
角括弧は filter の入れ子の上限の一段に数える。filter では ABNF のとおり valuePath の後の副属性を invalidFilter で拒否する。
RFC の文面から書いた参照実装との差分テストを valuePath に広げ、fuzz に解析と適用の前提のずれを探す性質を足した。
