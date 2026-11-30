---
status: pending
authors: [tn]
risk: low
reversibility: reversible
created_at: 2026-11-29
priority: p2
group: development-process
depends_on: []
change_kind: tooling
spec_impact: { kind: none, reason: "mise run test-conformance に OpenID Foundation の FAPI 2.0 の試験計画を足す。規範と製品のコードは変えない。スイートが見つけた違反は別の項目に起票する。" }
---

# FAPI 2.0 Security Profile の適合試験を、手元で手動実行できるようにする

## 動機

2026-12-01 の棚卸しで p2 に上げた。
実装済みの FAPI 2.0 のクライアント認証と送信者への束縛を独立したスイートで検査する。
mTLS の前提の準備は必要だが、外部の実テナントや初回リリースを待つ理由はなく、検証の強化として扱う。

[[wi-33-protocol-conformance-ci]] の起票は、OIDC Core と OAuth の基本のエンドポイントに加えて、FAPI 2.0 Security Profile の smoke と夜間の試験を対象にしていた。
[[wi-56538-run-the-openid-conformance-suite-on-demand]] は、mTLS の証明書と鍵の準備が要ることを理由に FAPI 2.0 を対象外にし、OIDC の basic の計画だけを `mise run test-conformance` にした。
IdMagic は FAPI 2.0 Security Profile（`docs/modules/oauth2/standards.md` の FAPI2-PROFILE-SELECTION、FAPI2-PAR-PKCE、FAPI2-CLIENT-AUTH、FAPI2-SENDER-CONSTRAINT）を実装しているが、独立の実装による判定をまだ受けていない。

## 対象範囲

- `fapi2-security-profile-final-test-plan` を `infra/conformance/plans.txt` に足す。変種は IdMagic が対応する組（`client_auth_type` は `private_key_jwt` と `mtls`、`sender_constrain` は `dpop` と `mtls`、`openid` は `openid_connect` と `plain_oauth`）から選ぶ。
- スイートが使うクライアントの鍵、mTLS のクライアント証明書、IdMagic の前段の mTLS（`BASE_MTLS_URL`、ポート 8444 の nginx と IdMagic 側の証明書の受け渡し）を、実行ごとに作る使い捨ての鍵で用意する。リポジトリには置かない。
- FAPI のクライアントを静的に登録する（スイートの FAPI 2.0 の計画は動的登録を前提にしない）。シードか管理 API で作る。
- 期待どおりの失敗と省略を、OIDC の計画と同じ規則で一覧に書く。

## 対象外

- `fapi2-message-signing-final-test-plan`。JAR と JARM が要るので、[[wi-293-request-object-jar-and-jarm-signed-authorization-messages]] の後にその項目で扱う。
- `fapi1-advanced-final-test-plan`。IdMagic は FAPI 1.0 を宣言していない。
- `fapi-ciba-id1-test-plan`。FAPI-CIBA は署名付きの要求を求めるが、IdMagic は CIBA-CORE-SIGNED-REQUEST を採らない。
- 毎回の CI と定期実行への組み込み。

## タスク

- [ ] T001 [Matrix] スイートの FAPI 2.0 の計画の変種と、IdMagic が対応する組を対応づける。
- [ ] T002 [Harness] 鍵と証明書の生成、mTLS の前段、静的なクライアントの登録を足す。
- [ ] T003 [Run] 計画を実行し、失敗を分類して一覧と起票に反映する。
- [ ] T004 [Docs] `docs/development/conformance-suite.md` に FAPI の計画の前提を書く。

## 検証

- `mise run test-conformance` が FAPI 2.0 の計画を最後まで実行し、一覧の外に失敗がない。

## リスク

mTLS の前段の構成を誤ると、IdMagic の違反と区別しにくい失敗になる。
