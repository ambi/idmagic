# easyssf による SSF の接続の確認

この文書は、独立した SSF の受信側である [easyssf](https://github.com/easyssf/easyssf) を IdMagic へ接続させ、標準の手順だけで接続を終えられるかを確かめる手順と、結果の読み方を定める。
Go のテストは、IdMagic が作った SET を同じ JOSE の実装で検証している。
送る側と読む側が標準を同じように読み違えると、外部の受信側が拒否する SET でもテストは通る。
この確認は、その食い違いを見つけるためにある。

## 実行

リポジトリの root で次を実行する。
Docker は使わない。
初回だけ、Java と、easyssf とその依存の JAR を取得する。

```sh
mise run test-easyssf
```

タスクは次を順に行う。

1. 固定した版の JAR を Maven Central から `.easyssf/` へ取得し、SHA-256 を照合する。
2. build tag `easyssf` の付いた `TestEasyssfConnectsToIdMagic` が、PostgreSQL の保存先で組んだ IdMagic を loopback で待ち受けさせ、デフォルト以外のテナントに `ssf.read` と `ssf.manage` を許可したクライアントを一つ置く。
3. `tools/easyssf-receiver/` の受信側を、発行者の URL、`client_id`、シークレットだけを渡して起動する。

SET の形、設定メタデータ、受信側によるストリームの管理を変えたときと、リリースの前に手で実行する。
外部の配布物に依存するので、CI のゲートには入れない。

## 判定

受信側の失敗か、届いた種類、主体、順序の違いがあれば、タスクは失敗する。
次の二つも満たさなければ失敗する。

- 送った 8 件の配送が、どれも一度目の試行で受理される。
- easyssf のログに、警告、エラー、SET の拒否がない。

| 段階 | 確かめること |
| --- | --- |
| REGISTERED | 設定メタデータを発見し、`client_credentials` のトークンでストリームを作れる |
| VERIFIED | 要求した `state` を持つ検証イベントを、`jwks_uri` の鍵で検証して受理する |
| PAUSED、RESUMING | 状態を `paused` に変えられ、その間に起きた失効が再開の前に届かない |
| RECEIVED `session-revoked` | 保持した失効が再開の後に届き、主体が `iss_sub`、理由が `reason_admin` である |
| RECEIVED `account-disabled`、`account-enabled`、`account-purged` | RISC の 3 種類が、`iss_sub` の主体で届く |
| RECEIVED `stream-updated` | 管理者の無効化と再有効化が、`disabled` と `enabled` として届く |
| RECEIVED `urn:idmagic:secevent:audit:UserUpdated` | 監査の SET を受理する |
| DELETED | ストリームを削除でき、一覧が空になる |

監査の種類は IdMagic の独自の URI なので、easyssf が判定するのは SET としての形と署名までである。

### 判定から外す点

配送先は公開の HTTPS に限る規則があり、手元の受信側へは直接届かない。
この確認では、登録した配送先への接続だけを loopback へ向け替える。
公開アドレスの検査、TLS、PostgreSQL での保存、`worker` の周期は、Go のテストが確かめる。
商用の受信製品との接続は確かめていない。

## 自身の受信側を接続する

IdMagic の利用者が受信側を接続するときも、渡すものは同じである。

1. 管理者が、`client_credentials` を使う confidential クライアントを登録し、`ssf.read` と `ssf.manage` を許可する。
2. 受信側に、テナントの発行者の URL、`client_id`、シークレットを設定する。
3. 受信側が公開の HTTPS のエンドポイントを Push の配送先として、ストリームを作る。

SET の `aud` は `client_id` になる。
受信側に audience の設定があれば、`client_id` を指定する。
受信側から外すときは、クライアントの許可を外すか、管理者がストリームを無効化する。
