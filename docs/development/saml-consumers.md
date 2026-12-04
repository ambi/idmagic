# 独立した SP による SAML の出力の判定

この文書は、IdMagic が SP へ渡す SAML の出力を、IdMagic と実装を共有しない SP に判定させる手順と、結果の読み方を定める。
Go のテストは、IdMagic が発行した Response の署名を、発行と同じ `goxmldsig` と `etree` で検証している。
発行する側と読む側が XML の正規化や署名の置き場所について同じ思い込みを持つと、外部の SP が拒否する出力でもテストは通る。
この判定は、その食い違いを見つけるためにある。

OAuth と OIDC の出力は [OpenID Foundation の適合試験スイート](conformance-suite.md)が判定する。

## 実行

リポジトリの root で次を実行する。
Docker とネットワークは使わず、2 秒ほどで終わる。

```sh
mise run test-saml-consumers
```

タスクは次を順に行う。

1. build tag `samlconsumers` の付いた `TestExportOutputsForSAMLConsumers` が、メモリの保存先で組んだ IdMagic の HTTP ハンドラーから出力を得て、`.saml-consumers/<時刻>/` に書き出す。
   出力は、IdP の署名の証明書、Assertion に署名した Response、Response に署名した Response、HTTP-Redirect の LogoutResponse のクエリ、SP の登録と要求に与えた値（`expectations.json`）である。
2. `tools/saml-consumers/` が、書き出した出力を [node-saml](https://github.com/node-saml/node-saml)（`tools/package.json` で版を固定する）の SP の処理で判定し、結果を同じディレクトリの `node-saml.txt` にも残す。

SAML の Response、Assertion、Single Logout の出力を変えたときと、リリースの前に手で実行する。
CI のゲートには入れていない。
既知の違反を一つ抱えている間は、ゲートにしても通過の意味が薄いためである。
既知の違反がなくなったら、CI での実行を検討し直す。

## 判定の選び方

SP には node-saml を使う。
署名の検証は xml-crypto で、Go の `goxmldsig` と正規化と署名の実装を共有しない。
passport-saml の中身として Node の SP で広く使われ、Bun で Docker なしに動く。
SimpleSAMLphp（PHP）も試したが、PHP の SP は今後の利用が広がらないと見て採らなかった。

各項目の期待は node-saml の判定ではなく一次資料の文面から書き、項目ごとに節を示す。
拒否を期待する項目は拒否の理由も照合する。
改ざんへの拒否が別の理由（宛先の違いなど）で起きていると、署名を見ていない SP でも項目が通ってしまうためである。

| 項目 | 期待 | 根拠 |
| --- | --- | --- |
| 二つの Response を受理し、要求に対応する Issuer、InResponseTo、NameID と形式を得る | 受理 | saml-profiles-2.0-os 4.1.4.2、4.1.4.3、4.1.4.5 |
| NameID を書き換えた Response | 署名の検証で拒否 | xmldsig-core 3.2.1 |
| Audience にない SP が受けた Response | Audience で拒否 | saml-core-2.0-os 2.5.1.4 |
| 別の IdP を信頼する SP が受けた Response | Issuer で拒否 | saml-profiles-2.0-os 4.1.4.2 |
| SP が送っていない要求への Response | InResponseTo で拒否 | saml-profiles-2.0-os 4.1.4.3 |
| HTTP-Redirect の LogoutResponse を、クエリの署名を検証して受理する | 受理 | saml-bindings-2.0-os 3.4.4.1、saml-profiles-2.0-os 4.4.4.2 |

### 判定から外す点

node-saml が一次資料より緩い点と、node-saml が扱わない出力は、項目にしない。

| 点 | 理由 |
| --- | --- |
| Response の `Destination` と `SubjectConfirmationData` の `Recipient` | node-saml 5.2.0 は不一致を debug のログに書くだけで拒否しない |
| IdP メタデータ | node-saml は IdP メタデータを読まず、証明書と entityID を設定で受け取る |

## 結果の読み方

項目ごとに次のどれかを出し、最後に集計を出す。

| 表示 | 意味 | 終了コード |
| --- | --- | --- |
| `MATCH` | 期待どおりに受理または拒否した | 0 |
| `KNOWN-VIOLATION` | IdMagic の出力が一次資料に反すると分かっていて、直す作業項目がある。表示した作業項目が直すまで不一致に数えない | 0 |
| `MISMATCH` | 期待と違う判定、または期待と違う理由での拒否 | 1 |
| `HARNESS-ERROR` | 改ざんの対象が見つからないなど、項目が成立しなかった | 3 |

`MISMATCH` が出たら、`detail` の node-saml の理由と、項目の根拠の節を読み、IdMagic の出力が一次資料に反するのか、node-saml の癖なのかを分ける。
一次資料への違反なら作業項目を起票し、`tools/saml-consumers/src/main.ts` の項目に `known` としてその項目を記す。
node-saml の癖なら、その点を[判定から外す点](#判定から外す点)へ移す。
Go のテストが出力を書き出せなかったときも、終了コードは 3 になる。

既知の違反は次のとおりである。

| 項目 | 違反 | 直す作業項目 |
| --- | --- | --- |
| HTTP-Redirect の LogoutResponse | 署名を XML の中に置き、クエリに `SigAlg` と `Signature` を付けない | [wi-29807](../../work-items/active/wi-29807-sign-redirect-logout-responses-in-the-query-string.md) |
