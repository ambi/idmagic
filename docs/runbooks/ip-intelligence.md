# IP の情報のデータの配置

## 着手条件

サインインのリスクに、見慣れない国と ASN、ありえない移動、匿名の IP の信号を加える場合に使う。
信号の条件は[サインインのリスク](../modules/authentication/features/sign-in-risk.md)、読む欄と失敗の扱いは [IP の情報](../modules/authentication/features/ip-intelligence.md)を参照する。

IdMagic はデータをダウンロードしない。
運用者がファイルを取得し、API サーバーのすべてのレプリカから読める場所へ置く。

## 最初に確認すること

- 送信元の IP を正しく解決できている。代理の背後では `TRUSTED_PROXY_CIDRS` を設定する。設定しないと、全員の IP が代理の IP になり、国と位置が得られない。
- API サーバーのメモリに、置くファイルの大きさの合計の 2 倍の余裕がある。読み直しの間は新旧のデータを同時に持つ。
- データの利用条件を満たせる。帰属の表示は管理コンソールが出すが、契約と更新の義務は運用者が負う。

## データを選ぶ

| データ | 得られる信号 | 取得と条件 |
| --- | --- | --- |
| [DB-IP Lite](https://db-ip.com/db/lite.php) の City と ASN | 国、ASN、移動 | 登録は不要。月に一回更新される。CC BY 4.0 |
| [IPinfo Lite](https://ipinfo.io/developers/ipinfo-lite-database) | 国、ASN | アカウントが要る。毎日更新される。CC BY-SA 4.0 |
| [MaxMind GeoLite](https://dev.maxmind.com/geoip/geolite2-free-geolocation-data/) の City と ASN | 国、ASN、移動 | アカウントとライセンスキーが要る。新しい公開から 30 日以内に古いデータを消す義務がある |
| [Tor の出口の一覧](https://check.torproject.org/torbulkexitlist) | 匿名の IP | 登録は不要。一時間に一回の取得で足りる |

位置を持つデータがなければ、`impossible_travel` は出ない。
MaxMind だけが位置の精度の半径を持つので、ありえない移動の誤検知を減らしたい場合は MaxMind を選ぶ。

## 取得と更新

同じファイルシステムの一時ファイルへ書き、検査してから名前を変えて置き換える。
途中まで書いたファイルを IdMagic に読ませないためである。

```sh
set -eu
dir=/var/lib/idmagic/ip
curl -fsS --max-time 60 -o "$dir/tor-exits.txt.new" https://check.torproject.org/torbulkexitlist
test -s "$dir/tor-exits.txt.new"
mv "$dir/tor-exits.txt.new" "$dir/tor-exits.txt"
```

DB-IP Lite は、年月を含む名前の gzip のファイルで配られるので、展開してから置き換える。

```sh
set -eu
dir=/var/lib/idmagic/ip
month=$(date -u +%Y-%m)
for name in city asn; do
  curl -fsS --max-time 600 -o "$dir/$name.mmdb.gz" "https://download.db-ip.com/free/dbip-$name-lite-$month.mmdb.gz"
  gunzip -c "$dir/$name.mmdb.gz" > "$dir/$name.mmdb.new"
  mv "$dir/$name.mmdb.new" "$dir/$name.mmdb"
  rm "$dir/$name.mmdb.gz"
done
```

Tor の一覧は一時間ごと、MMDB は提供元の更新の間隔に合わせ、cron か Kubernetes の CronJob で実行する。

## 設定する

```sh
IP_INTELLIGENCE_DATABASES=/var/lib/idmagic/ip/city.mmdb,/var/lib/idmagic/ip/asn.mmdb
TOR_EXIT_LIST_FILE=/var/lib/idmagic/ip/tor-exits.txt
```

API サーバーを再起動する。
ファイルを開けなければ、パスと理由を示して起動を中止する。
コンテナでは、ファイルを置いたディレクトリを読み取り専用でマウントする。ファイルを一つだけマウントすると、名前の変更による置き換えがコンテナへ届かない。
新しい環境では、API サーバーより先に最初の取得を済ませる。

## 確認する

1. 起動のログに `IP intelligence loaded` が、設定したファイルの数とともに出る。
2. 公開の IP からサインインし、監査イベントの `UserAuthenticated` に `countryCode` がある。
3. 管理コンソールのリスクのあるサインインのページに、データの提供元へのリンクが出る。
4. ファイルを置き換えてから 2 分以内に、`IP intelligence reloaded` がログに出る。

国と ASN の信号は、設定した後に User がサインインを一回完了するまで出ない。

## 障害対応

| 症状 | 原因と対処 |
| --- | --- |
| 起動時に `configure IP intelligence` で止まる | 示されたパスのファイルを直す。取得をやり直せない場合は、設定からそのファイルを外して起動する |
| `IP intelligence reload failed` が一分ごとに出る | 置き換えたファイルが壊れている。直前のデータで動き続けているので、取得をやり直す |
| `countryCode` が出ない | IP が非公開のアドレスになっている。監査イベントの `ip` を見て、`TRUSTED_PROXY_CIDRS` を直す |
| 多くの User に `impossible_travel` が出る | 企業のネットワークの出口が複数の国にある。精度の半径を持つデータへ替えるか、位置を持たない国のデータベースにする |

## 元に戻す

二つの設定を外して再起動する。
信号と国コードの記録が止まり、残った直前の位置と、国と ASN の性質は 90 日で消える。
