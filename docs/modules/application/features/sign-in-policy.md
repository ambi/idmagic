# サインインポリシー

## 概要

この文書は、アプリケーションごとのサインインポリシーと、テナントのデフォルトのサインインポリシーの仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | ポリシーの設定、実効のポリシーの選択、フェデレーションの開始のときの評価、デフォルトより弱いポリシーの警告 |
| 行為者 | テナント管理者（設定）、System（フェデレーションの開始のときの評価） |
| 扱わないもの | ステップアップ認証そのものは `Authentication` と `OAuth2` が扱う |

## モデル

ポリシーには、評価器が実際に確かめられる値だけを設定できる。

| 規則の項目 | 内容 |
| --- | --- |
| 必須の認証強度 | 自由な入力ではなく、`password` または `mfa` に制約した `RequiredAuthnStrength`。内部の ACR の URN と AMR の値へ一対一で対応付ける |
| `allow_trusted_device` | `mfa` を要求する規則で、Authentication の信頼済みデバイス（AMR の `tdev`）で満たしてよいか。デフォルトは `true`。`false` は毎回の MFA を意味する |
| `reauth_max_age_seconds` | Authentication のステップアップ認証の直近性に対して評価する |
| `network_allow_cidrs` | 保存の時点で検証した CIDR に対して、要求元のクライアントの IP を検査する |
| `min_sign_in_risk` | `low`、`medium`、`high` のいずれか。Authentication が一次認証の時点で算出した[サインインのリスク](../../authentication/features/sign-in-risk.md)がこの水準以上のときだけ、規則を適用する。省略した規則はすべてのサインインに適用する |
| `min_user_risk` | `low`、`medium`、`high` のいずれか。評価の時点の[利用者のリスク](../../authentication/features/user-risk.md)がこの水準以上のときだけ、規則を適用する。`min_sign_in_risk` と両方を指定した規則は、両方を満たすときだけ適用する |
| `block_access` | `min_sign_in_risk` か `min_user_risk` を持つ規則だけに指定できる。規則を適用したら、ステップアップ認証の機会を与えずに拒否する。デフォルトは `false` |
| `require_password_change` | `min_user_risk` と `mfa` を持つ規則だけに指定できる。規則を適用したら、第二要素の後にパスワードの変更を求める。デフォルトは `false` |

評価器が確かめられない端末の条件は受け付けない。
自由な入力の認証強度や端末の条件を許すと、保存はできるのに評価で必ず落ちる設定が作れてしまうからである。

テナントのデフォルトとアプリケーションごとのポリシーは合成せず、後者で上書きする。
アプリケーションが有効な規則を一つでも定義していれば、その規則がテナントのデフォルトを完全に置き換え、定義がなければデフォルトをそのまま適用する。
新しいテナントは、規則が空の、すべてを許すデフォルトから始める。

- **判断**：上書きにする理由は、[テナントのデフォルトとアプリケーションごとのポリシーを合成せず上書きにする](../decisions.md#テナントのデフォルトとアプリケーションごとのポリシーを合成せず上書きにする)。
- **判断**：信頼済みデバイスを属性で表す理由は、[信頼済みデバイスでの充足を Mfa の規則の属性として表す](../decisions.md#信頼済みデバイスでの充足を-mfa-の規則の属性として表す)。
- **判断**：弱いポリシーを禁じない理由は、[デフォルトより弱いポリシーを禁じず警告にする](../decisions.md#デフォルトより弱いポリシーを禁じず警告にする)。
- **判断**：リスクの規則の MFA を記憶済みの端末で満たさないのは、見慣れない端末とネットワークがリスクの理由であり、Auth0 の Adaptive MFA も既存の MFA のセッションで省略させないからである。第二要素を登録していない利用者を拒否するのは、リスクのあるサインインの途中で登録を許すと、パスワードを持つ攻撃者が自分の第二要素を登録できるからである。Microsoft Entra ID Protection も、この利用者を修復できないものとしてブロックする。

## 操作

### 管理者によるアプリケーションごとのポリシーの設定

#### REQ-APPLICATION-009 管理者はアプリケーション別サインインポリシーを設定できる

- 管理者がアプリケーションのサインインポリシーを保存したとき、Application は、規則を保存し、`AppSignInPolicyUpdated` を発行する。
- 管理者が Agent のサインインポリシー（[REQ-OAUTH2-142](../../oauth2/features/authorization.md)）を保存したとき、Application は、アプリケーションと同じ検証で規則を保存し、`AgentSignInPolicyUpdated` を発行する。
- 管理者が規則を保存したとき、Application は、必須の認証強度の省略を `password` として、`allow_trusted_device` の省略を `true` として扱い、許可する CIDR を正規化して保存する。
- 名前のない規則、重複する規則の ID、`password` と `mfa` 以外の認証強度、CIDR として読めない値、0 以下の `reauth_max_age_seconds` を含むポリシーを保存しようとした場合、Application は、400 と `invalid_sign_in_policy` で拒否し、保存済みのポリシーを変えない。
- MFA の登録の猶予を、`mfa` 以外の規則か、`min_sign_in_risk` か `min_user_risk` を持つ規則に指定するか、適用の開始日時か正の猶予期間を伴わずに指定するか、過去の適用の開始日時で指定した場合、Application は、400 と `invalid_sign_in_policy` で拒否する。
- `block_access` を `min_sign_in_risk` も `min_user_risk` もない規則に指定するか、`low`、`medium`、`high` 以外の `min_sign_in_risk` か `min_user_risk` を含むポリシーを保存しようとした場合、Application は、400 と `invalid_sign_in_policy` で拒否し、保存済みのポリシーを変えない。
- `require_password_change` を、`min_user_risk` のない規則、`mfa` 以外の規則、`block_access` の規則のいずれかに指定した場合、Application は、400 と `invalid_sign_in_policy` で拒否し、保存済みのポリシーを変えない。
- 利用者がアプリケーションへフェデレーションするとき、Application は、トークンまたは Assertion の発行の前に、実効のポリシーの有効な規則を評価する。
- 認証のサインインのリスクが規則の `min_sign_in_risk` より低い間、Application は、その規則を評価しない。
- サインインのリスクを評価していない認証を評価するとき、Application は、`min_sign_in_risk` を満たしたものとして規則を評価する。
- 利用者のリスクが規則の `min_user_risk` より低い間、Application は、その規則を評価しない。
- 利用者のリスクを読めない場合、Application は、フェデレーションを拒否する。
- 規則が拒否、ステップアップ認証、パスワードの変更のうち複数を求めるとき、Application は、この順に優先する。
- `require_password_change` の規則を適用し、認証強度が足りているとき、Application は、認可コードを発行せずに [REQ-AUTHENTICATION-051](../../authentication/features/password.md) の変更へ進ませ、変更の後にフェデレーションを完了させる。
- `require_password_change` の規則を、SAML、WS-Federation、WS-Trust、`prompt=none` の認可要求のいずれかに適用するか、パスワードの資格情報を持たない User に適用する場合、Application は、フェデレーションを拒否する。
- `block_access` の規則を適用するとき、Application は、ステップアップ認証の機会を与えずにフェデレーションを拒否し、`AppAccessDeniedByPolicy` を発行する。
- `min_sign_in_risk` か `min_user_risk` を持つ `mfa` の規則を評価するとき、Application は、記憶済みの端末を数えず、実際の第二要素だけで規則を満たす。
- 空でない CIDR の許可リストにクライアントの IP が含まれないか、クライアントの IP を特定できない場合、Application は、ステップアップ認証の機会を与えずにフェデレーションを拒否し、`AppAccessDeniedByPolicy` を発行する。
- 認証強度が規則の要求に届かないか、ステップアップ認証から `reauth_max_age_seconds` を過ぎた場合、Application は、ステップアップ認証を要求し、`AppStepUpRequired` と `AppAccessDeniedByPolicy` を発行し、認証強度を上げた後にフェデレーションを完了させる。
- 認証の文脈を得られない場合、Application は、フェデレーションを拒否する。
- **例**：EX-APPLICATION-009-01、EX-APPLICATION-009-02、EX-APPLICATION-009-03

### 管理者によるテナントのデフォルトのポリシーの設定

#### REQ-APPLICATION-010 管理者はテナントデフォルトサインインポリシーを設定し全アプリに適用できる

- 管理者がテナントのデフォルトのサインインポリシーを保存したとき、Application は、規則を保存し、`TenantDefaultSignInPolicyUpdated` を発行する。
- 有効な規則を一つ以上持つアプリケーションでは、Application は、そのアプリケーションの規則だけを評価し、テナントのデフォルトを合成しない。
- 有効な規則を持たないアプリケーションでは、Application は、テナントのデフォルトの規則を評価する。
- 新しいテナントでは、Application は、規則が空のデフォルトを使い、フェデレーションに追加の要件を課さない。
- 管理者がデフォルトより弱いアプリケーションのポリシーを保存したとき、Application は、警告を返して保存を受け付け、そのアプリケーションだけに弱いポリシーを適用する。
- 管理者がアプリケーションの編集画面を開いたとき、Application は、テナントのデフォルト、そのアプリケーションの上書き、実効のポリシーを分けて返す。
- 管理者がデフォルトのポリシーの画面を開いたとき、Application は、有効な User のうち MFA を登録していない人数と、適用の開始日時の後に利用できなくなる User への影響を表示する。
- **例**：EX-APPLICATION-010-01、EX-APPLICATION-010-02

### IdMagic 自身の画面へのサインインでの評価

#### REQ-APPLICATION-016 IdMagic 自身の画面へのサインインにはテナントのデフォルトのポリシーを適用する

- 利用者が IdMagic 自身の管理コンソールかアカウントポータルへサインインするとき、Application は、テナントのデフォルトの規則を評価し、規則を満たすまでサインインを完了させない。
- 認証強度が規則の要求に届かず、利用者が第二要素を登録している場合、Application は、ステップアップ認証を要求し、第二要素が成立するまで管理コンソールへ戻さず、認可コードを発行しない。
- 認証強度が規則の要求に届かず、利用者が第二要素を登録しておらず、MFA の登録も始められない場合、Application は、403 と `access_denied` で拒否する。
- 規則がクライアントのネットワークを許可しない場合、Application は、ステップアップ認証の機会を与えずに 403 と `access_denied` で拒否する。
- `block_access` の規則を適用するとき、Application は、ステップアップ認証の機会を与えずに 403 と `access_denied` で拒否する。
- `require_password_change` の規則を適用し、認証強度が足りているとき、Application は、[REQ-AUTHENTICATION-051](../../authentication/features/password.md) の変更を終えるまでサインインを完了させない。
- パスワードの資格情報を持たない利用者に `require_password_change` の規則を適用する場合、Application は、403 と `access_denied` で拒否する。
- `min_sign_in_risk` か `min_user_risk` を持つ規則が MFA を求め、利用者が第二要素を登録していない場合、Application は、MFA の登録を始めずに 403 と `access_denied` で拒否する。
- `prompt=none` の認可要求がステップアップ認証かパスワードの変更を必要とする場合、Application は、`login_required` を返し、認可コードを発行しない。
- ステップアップ認証を始めるログインセッションが失効している場合、Application は、401 と `authentication_required` で拒否する。

## セキュリティ上の考慮

ポリシーは、割り当てと同じ関門で評価するので、別のプロトコルを入口に選んでも評価を迂回できない。
評価はすべてフェイルクローズで行う。
空でない CIDR の許可リストにクライアントの IP が一致しない場合と、要求元のクライアントの IP を特定できない場合は、ステップアップ認証の機会とせず、無条件に拒否する。

テナントのデフォルトのサインインポリシーは Application 単位ではなくテナントの設定なので、API アクセストークンでは `settings:read` と `settings:write` に対応させる。

## 実現方式

### アーキテクチャ

外向きの要件と TypeSpec の契約はこの機能で維持し、条件の定義、検証、選択、評価と保存は [SignInPolicy](../../sign-in-policy/README.md)が担当する。
Application は割り当てを確認する関門で公開の評価を使い、Authentication は IdMagic 自身のサインインで同じ定義と評価を使う。

ポリシーの選択処理がテナントのデフォルトとアプリケーションごとのポリシーのどちらか一方を選び、共通のフェイルクローズの評価器に渡す。
各アプリケーションに実際に適用されるポリシーを、一つの形で確かめられる。

評価器は SignInPolicy が定める読み取り専用の `SignInAuthentication` を入力にする。
認証待ち、MFA の成立、実際の第二要素の成立、認証時刻、ステップアップ時刻だけを読み、Authentication の保存表現と認証方式の語彙には依存しない。
Authentication の認証結果がこの契約を満たし、ACR と AMR の解釈を既存の関数で認証事実へ射影する。

記憶済み端末での充足を認めるかは SignInPolicy がポリシーから判断し、実際の第二要素と記憶済み端末が同時にあっても区別を保つ。
評価するルールがあるときは、認証結果がない場合も入力の認証待ちとして扱い、ポリシー評価を拒否する。

デフォルトとの比較では、要求する認証強度を下げる、再認証の時間の制限を緩めるか外す、許可するネットワークを広げる、デフォルトが禁じている信頼済みデバイスによる充足を許す、リスクの規則を外す、`min_sign_in_risk` か `min_user_risk` を上げる、ブロックをパスワードの変更か MFA の要求に変える、パスワードの変更を MFA だけの要求に変える場合に、`weaker_than_default` を立てる。

評価器は、規則の `min_sign_in_risk` と、`SignInAuthentication` が返すサインインのリスクを比べ、届かない規則を読み飛ばす。
リスクを返さない認証（セッションを持たない WS-Trust や ID-JAG の文脈）では、サインインのリスクを条件にしたすべての規則を適用する。

利用者のリスクは認証の結果に含めず、Authentication が満たす契約で評価の時点に読む。
`min_user_risk` を持つ有効な規則がなければ読まない。
読む契約を結んでいない構成では、`min_user_risk` を満たしたものとして扱い、`require_password_change` は拒否に倒す。
パスワードの変更で解消したかを確かめられず、変更を繰り返し求めることになるからである。

認証強度が足りないとき、OIDC、WS-Fed とデバイス認可は既存のステップアップ認証の流れへ送れる。
デバイス認可は第二要素後の戻り先に元のユーザーコードを持たせ、戻った後の承認で再評価するため、認証の間に割り当てやポリシーが変わっても古い許可を使わない。
SAML と WS-Trust には遷移先となるステップアップ認証の仕組みがまだないので、明示的な拒否の理由を付けて、プロトコルのトランザクションを直ちに止める。

### データ

デフォルトのポリシーは通常のテーブルのレコードとして保存する。
規則を空にするかレコードを削除すれば、スキーマを変えずに、すべてを許す状態へ戻せる。
