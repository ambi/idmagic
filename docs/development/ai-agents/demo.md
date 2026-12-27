# Claude Code で見せるデモ

このデモは、管理画面の割り当てを変えるだけで、Claude Code が社内の文書にできることが変わる様子を 5 分で見せる。
環境は使い捨てで、終了するとデータは消える。

## 準備

[開発環境](../local-development.md#環境の準備)と Claude Code を用意し、次を実行する。

```sh
mise run demo-agent
```

文書を読み書きする MCP サーバーと、その手前の MCP Gateway、IdMagic が起動し、Claude Code に追加するコマンドと、次の二つの画面の URL が端末に表示される。

| 画面 | 決めること |
| --- | --- |
| IdMagic の割り当ての画面 | 誰とどのエージェントが、どのスコープを使えるか |
| Gateway のポリシーの画面 | どのツールに、どのスコープが要るか |

IdMagic が Claude Code の公開する登録情報を取得するので、インターネットへの接続が要る。
ログインを求められたら、どの画面でもユーザー名に `alice`、パスワードに `demo-password-1234` を入力する。

## 手順

`claude` で始まるコマンドは、別の端末の同じディレクトリで実行する。

1. **つなぐ**。次を実行すると、ブラウザーが開く。ログインし、Claude Code のアクセスを許可する。

   ```sh
   claude mcp add --transport http docs http://localhost:8090/t/default/mcp/docs
   claude mcp login docs
   ```

2. **読む**。`claude` を起動し、「docs の文書 handbook を読んで」と頼むと、就業規則が返る。
   `/mcp` で `docs` のツールを開くと、`read_document` だけがある。
   理由は二つの画面で分かる。Gateway のポリシーの画面では、`write_document` に `docs.write` が要る。IdMagic の割り当ての画面では、ユーザーの alice に `docs.write` があるが、Claude Code には `docs.read` しかない。使えるのは、両方に割り当てたスコープだけである。
3. **更新を許す**。IdMagic の割り当ての画面の「使えるエージェント」で、Claude Code の `docs.write` にチェックを付けて「変更」を押す。
   Claude Code を終了し、`claude mcp login docs` で許可し直してから起動する。「docs の handbook の始業を 10 時に変えて」と頼むと、`write_document` で更新できる。
4. **取り消す**。IdMagic の割り当ての画面で、Claude Code の「取り消す」を押して確定する。
   Claude Code を終了し、`claude mcp login docs` を実行すると、`access_denied` で拒否される。

Gateway の設定は、最後まで変えない。
デモを起動した端末には、MCP サーバーまで届いた呼び出しだけが `executed:` の行で出る。
つなぎ直さない場合も、発行済みのトークンは 60 秒以内に切れ、取り消した後は使えなくなる。

## 片付け

デモの端末で Ctrl-C を押し、`claude mcp remove docs` を実行する。
