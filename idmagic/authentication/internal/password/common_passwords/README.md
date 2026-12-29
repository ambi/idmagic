# よくあるパスワードの辞書

`common_passwords.txt.gz` は、パスワードを決めるときに拒否する語の一覧である。1 行に 1 語を小文字で、バイト順に並べる。

出典は [SecLists](https://github.com/danielmiessler/SecLists) の `Passwords/Common-Credentials/xato-net-10-million-passwords-1000000.txt`（コミット `c205c36a445bff37f8e58a9ec829105cd4975c58`、2026-12-30 取得）で、MIT License に従う。
ライセンスの本文は `LICENSE-SecLists.txt` にある。

出典から次の順で作る。

1. ASCII の印字文字だけからなる 12〜128 文字の行を選ぶ。
2. 小文字にする。
3. メールアドレスを含みうる、`@` のある行を除く。
4. 重複を除き、バイト順に並べ、`gzip -9 -n` で圧縮する。
