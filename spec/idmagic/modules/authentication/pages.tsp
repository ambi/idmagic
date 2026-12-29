namespace IdMagicUi;

model IdentityProviderPages {
  @page(#{...adminContext, id: "admin-identity-providers", name: "外部 ID プロバイダーの一覧", entry: "管理メニュー", purpose: "外部認証の接続状態と設定を管理する", content: #["接続方式、状態と選択対象の概要", "接続テスト、有効化、無効化と削除確認"]}) @category(Category.federation)
  list: PageData<{
    @transition(#{...update, event: "再取得または接続テスト", result: "接続状態またはテスト結果を表示する"}, IdentityProviderPages.list) @uses(IdMagic.Authentication.Operations.ListIdentityProviderConnections, IdMagic.Authentication.Operations.TestIdentityProviderConnection) refresh: unknown;
    @transition(#{...update, event: "有効化または無効化・削除を確認", result: "対象の状態と一覧を更新する"}, IdentityProviderPages.list) @uses(IdMagic.Authentication.Operations.ActivateIdentityProviderConnection, IdMagic.Authentication.Operations.DisableIdentityProviderConnection, IdMagic.Authentication.Operations.DeleteIdentityProviderConnection) status: unknown;
    @transition(#{event: "登録"}, IdentityProviderPages.create) create: unknown;
    @transition(#{event: "詳細"}, IdentityProviderPages.detail) detail: unknown;
    @transition(#{event: "編集"}, IdentityProviderPages.edit) edit: unknown;
  }, ListStates>;
  @page(#{...adminContext, id: "admin-identity-provider-detail", name: "外部 IdP の詳細", entry: "外部 IdP 一覧", purpose: "認証先の接続、マッピングと状態を確認する", content: #["接続設定と属性マッピング", "接続テスト、有効化と停止・削除の確認"]}) @category(Category.federation)
  detail: PageData<{
    @transition(#{event: "編集"}, IdentityProviderPages.edit) edit: unknown;
    @transition(#{...update, event: "接続をテスト", result: "テスト結果を表示する"}, IdentityProviderPages.detail) @uses(IdMagic.Authentication.Operations.TestIdentityProviderConnection) test: unknown;
    @transition(#{...update, event: "有効化または無効化を確認", result: "接続状態を更新する"}, IdentityProviderPages.detail) @uses(IdMagic.Authentication.Operations.ActivateIdentityProviderConnection, IdMagic.Authentication.Operations.DisableIdentityProviderConnection) toggle: unknown;
    @transition(#{event: "削除を確認", condition: "削除が成功", result: "一覧へ戻る"}, IdentityProviderPages.list) @uses(IdMagic.Authentication.Operations.DeleteIdentityProviderConnection) delete: unknown;
    @transition(#{event: "戻る"}, IdentityProviderPages.list) back: unknown;
  }>;
  @page(#{...adminContext, id: "admin-identity-provider-create", name: "外部 IdP の登録", entry: "外部 IdP 一覧", purpose: "接続方式、認証先と属性マッピングを登録する", content: #["方式別の設定とメタデータ取得候補", "属性とロールの対応", "作成とキャンセル"]}) @category(Category.federation)
  create: PageData<{
    @transition(#{...update, event: "メタデータを取得", result: "設定に適用できる候補を表示する"}, IdentityProviderPages.create) @uses(IdMagic.Authentication.Operations.PreviewIdentityProviderMetadata) preview: unknown;
    @transition(#{event: "登録", condition: "登録が成功", result: "接続の詳細へ進む"}, IdentityProviderPages.detail) @uses(IdMagic.Authentication.Operations.CreateIdentityProviderConnection) save: unknown;
    @transition(#{event: "キャンセル"}, IdentityProviderPages.list) cancel: unknown;
  }>;
  @page(#{...adminContext, id: "admin-identity-provider-edit", name: "外部 IdP の編集", entry: "一覧または詳細", purpose: "接続と属性マッピングを変更し試す", content: #["現在の接続設定", "メタデータの取得候補", "サンプルのクレームによるマッピングの試行"]}) @category(Category.federation)
  edit: PageData<{
    @transition(#{...update, event: "メタデータ取得またはマッピングの試行", result: "候補または変換結果を表示する"}, IdentityProviderPages.edit) @uses(IdMagic.Authentication.Operations.PreviewIdentityProviderMetadata, IdMagic.Authentication.Operations.PreviewIdentityProviderMapping) preview: unknown;
    @transition(#{event: "保存", condition: "更新が成功", result: "詳細へ戻る"}, IdentityProviderPages.detail) @uses(IdMagic.Authentication.Operations.UpdateIdentityProviderConnection) save: unknown;
    @transition(#{event: "キャンセル"}, IdentityProviderPages.detail) cancel: unknown;
  }>;
}

model RiskySignInPages {
  @page(#{...adminContext, id: "admin-risky-sign-ins", name: "リスクのあるサインイン", entry: "管理メニュー", purpose: "リスクのあるサインインを調べ、安全または侵害を確認して処置する", content: #["確認の状態による絞り込みとページ送り", "ユーザー、水準、信号、日時、IP、国と User-Agent", "確認の状態と、確認した日時", "操作の結果を示す確認ダイアログ", "IP のデータの提供元"]}) @category(Category.security)
  list: PageData<{
    @transition(#{...update, event: "絞り込み・再取得・ページ送り", result: "条件に合う記録を表示する"}, RiskySignInPages.list) @uses(IdMagic.Authentication.Operations.ListRiskySignIns, IdMagic.Authentication.Operations.ListIPDataSources) search: unknown;
    @transition(#{...update, event: "安全を確認", condition: "安全と確認していない記録", result: "端末、ネットワーク、国、ASN を見慣れたものにし、状態を更新する"}, RiskySignInPages.list) @uses(IdMagic.Authentication.Operations.ConfirmRiskySignInSafe) confirmSafe: unknown;
    @transition(#{...update, event: "侵害を確認", condition: "侵害と確認していない記録", result: "ユーザーのセッションを終わらせ、状態を更新する"}, RiskySignInPages.list) @uses(IdMagic.Authentication.Operations.ConfirmRiskySignInCompromised) confirmCompromised: unknown;
    @transition(#{event: "ユーザーを選択"}, AdminUserPages.detail) user: unknown;
  }, ListStates>;
}

const signInContext = #{area: Area.authentication, actor: "認証を受ける利用者", entry: "認可フロー、メールのリンクまたは直接アクセス", context: "対象テナントの認可トランザクションとセッションの Cookie。CSRF は表示 API から取得する。", references: #["[共通のフォーム規則](user-interface.md#フォームと検証)"]};

/** Authentication が主担当となる認証のページ。 */
model AuthenticationPages {
  // 経路は kind を認可トランザクションから決めるため、route を明示する。
  @page(#{...signInContext, id: "login", name: "ログイン", route: "/login", purpose: "資格情報または既存の認証手段で認証を開始する", content: #["ユーザー名とパスワード", "Windows 統合認証の入口", "外部 IdP の入口", "パスワード再設定の入口"]})
  @category(Category.signIn)
  login: PageData<{
    @transition(#{event: "ログイン", condition: "第二要素が必要", result: "第二要素の選択と入力を表示する", data: "認可トランザクション、return_to"}, AuthenticationPages.totp) @uses(IdMagic.Authentication.Operations.SubmitBrowserLogin) signIn: unknown;
    @transition(#{event: "ログイン", condition: "認証が成立し追加の対話が不要", result: "認可の結果を返す", toState: "external", data: "認可コードと state"}, Destinations.client) @uses(IdMagic.Authentication.Operations.SubmitBrowserLogin) complete: unknown;
    @transition(#{event: "外部 IdP を選択", result: "選択した IdP の認証へ進む", toState: "external", data: "IdP の識別子、return_to"}, Destinations.idp) federate: unknown;
    @transition(#{event: "パスワードを忘れた"}, AuthenticationPages.forgotPassword) reset: unknown;
    @transition(#{event: "ログイン", condition: "認証の失敗", result: "失敗を表示して入力を保持する", toState: "error", mode: "data"}, AuthenticationPages.login) failure: unknown;
  }>;

  @page(#{...signInContext, id: "totp", name: "二要素認証", route: "/totp", purpose: "利用可能な認証手段で第二要素を確認する", content: #["TOTP、パスキーと回復コードの切り替え", "認証コードの入力", "デバイスを記憶する選択"]})
  @category(Category.signIn)
  totp: PageData<{
    @transition(#{event: "認証", condition: "第二要素が成立し認可が完了", result: "認可の結果を返す", toState: "external", data: "認可トランザクション"}, Destinations.client) @uses(IdMagic.Authentication.Operations.SubmitBrowserTotp, IdMagic.Authentication.Operations.SubmitBrowserRecoveryCode, IdMagic.Authentication.Operations.SubmitBrowserWebAuthn) verify: unknown;
    @transition(#{event: "認証", condition: "コードまたはパスキーの確認に失敗", result: "選択した手段と問題を表示する", toState: "error", mode: "data"}, AuthenticationPages.totp) failure: unknown;
  }>;

  @page(#{...signInContext, id: "forgot-password", name: "パスワード再設定の依頼", purpose: "登録したメールアドレスへ再設定の案内を依頼する", content: #["メールアドレス", "送信後の案内", "ログインへの戻り先"]})
  @category(Category.recovery)
  forgotPassword: PageData<{
    @transition(#{event: "案内を送信", condition: "送信要求を受理", result: "対象の存在を明かさず案内を表示する", toState: "external", data: "再設定リンク"}, Destinations.email) @uses(IdMagic.Authentication.Operations.RequestPasswordReset) send: unknown;
    @transition(#{event: "ログインへ戻る"}, AuthenticationPages.login) back: unknown;
    @transition(#{event: "案内を送信", condition: "要求を受理できない", result: "入力を残して問題を表示する", toState: "error", mode: "data"}, AuthenticationPages.forgotPassword) failure: unknown;
  }>;

  @page(#{...signInContext, id: "reset-password", name: "パスワードの再設定", purpose: "メールのリンクから新しいパスワードを設定する", content: #["新しいパスワード", "リンクの有効性", "変更の完了とログインへの入口"]})
  @category(Category.recovery)
  resetPassword: PageData<{
    @transition(#{event: "変更", condition: "変更に成功", result: "変更完了とログインの入口を表示する", toState: "success", data: "token、new_password", mode: "data"}, AuthenticationPages.resetPassword) @uses(IdMagic.Authentication.Operations.ResetPasswordWithToken) reset: unknown;
    @transition(#{event: "ログインへ戻る", from: "success", condition: "パスワードの変更後", result: "ログインの入口を表示する"}, AuthenticationPages.login) backAfterReset: unknown;
    @transition(#{event: "ログインへ戻る"}, AuthenticationPages.login) back: unknown;
    @transition(#{event: "変更", condition: "期限切れ、使用済みまたは変更の拒否", result: "問題を表示し、必要なら再設定の依頼へ案内する", toState: "error", mode: "data"}, AuthenticationPages.resetPassword) failure: unknown;
  }>;
}

@flow(#{id: "recover-password", name: "メールからパスワードを再設定する", goal: "再設定の案内を受け取り、新しいパスワードを設定してログインへ戻る。", notes: #["通知メールは IdMagic の外で利用者が読む表示として区別する。", "期限切れや使用済みリンクの扱いは、パスワード再設定ページの操作表に示す。"]})
model RecoverPasswordFlow {
  @view(#{state: "ready", visible: #["登録したメールアドレスの入力"]}, AuthenticationPages.forgotPassword)
  request: unknown;
  @view(#{state: "external", visible: #["一回限りの再設定リンク"]}, Destinations.email)
  email: unknown;
  @view(#{state: "ready", visible: #["新しいパスワードの入力"]}, AuthenticationPages.resetPassword)
  reset: unknown;
  @view(#{name: "パスワードの変更完了", state: "success", visible: #["変更完了の案内", "ログインへの入口"]}, AuthenticationPages.resetPassword)
  completed: unknown;
  @view(#{state: "ready", visible: #["ユーザー名とパスワードの入力"]}, AuthenticationPages.login)
  login: unknown;
  @flowLink(#{trigger: "再設定の案内を送信", action: "send"}, RecoverPasswordFlow.request, RecoverPasswordFlow.email)
  send: unknown;
  @flowLink(#{trigger: "メールのリンクを開く"}, RecoverPasswordFlow.email, RecoverPasswordFlow.reset)
  openLink: unknown;
  @flowLink(#{trigger: "新しいパスワードを保存", action: "reset"}, RecoverPasswordFlow.reset, RecoverPasswordFlow.completed)
  save: unknown;
  @flowLink(#{trigger: "ログインへ戻る", action: "backAfterReset"}, RecoverPasswordFlow.completed, RecoverPasswordFlow.login)
  returnToLogin: unknown;
}

model AccountAuthenticationPages {
  @page(#{...accountContext, id: "change-password", name: "パスワード変更", entry: "本人のセキュリティ設定", purpose: "現在のパスワードを確認して新しいパスワードへ変更する", content: #["現在と新しいパスワード", "パスワードの表示切り替え", "ポリシー違反と変更結果"]})
  @category(Category.security)
  password: PageData<{
    @transition(#{...update, event: "変更", condition: "更新が成功", result: "完了を表示する"}, AccountAuthenticationPages.password) @uses(IdMagic.Authentication.Operations.ChangePassword) save: unknown;
    @transition(#{...update, event: "変更", condition: "現在のパスワードが違う、ポリシー違反または更新失敗", result: "変更せず理由を表示する", toState: "error"}, AccountAuthenticationPages.password) failure: unknown;
    @transition(#{event: "戻る", condition: "管理者"}, FrontendPages.admin) backAdmin: unknown;
    @transition(#{event: "戻る", condition: "管理者以外"}, AccountProfilePages.profile) back: unknown;
  }>;

  @page(#{...accountContext, id: "account-security", name: "本人のセキュリティ設定", entry: "アカウントポータル", purpose: "認証手段、回復コード、記憶済みデバイスと通知を管理する", content: #["TOTP の登録状態と登録用 QR", "パスキー一覧", "回復コードの残数と発行直後のコード", "記憶済みデバイス", "通知設定", "リンク済み外部 ID と連携の解除"]})
  @category(Category.security)
  security: PageData<{
    @transition(#{event: "パスワードを変更"}, AccountAuthenticationPages.password) password: unknown;
    @transition(#{...update, event: "TOTP の登録を開始", condition: "未登録", result: "設定キーと QR を表示する"}, AccountAuthenticationPages.security) @uses(IdMagic.Authentication.Operations.StartTotpEnrollment) startTotp: unknown;
    @transition(#{...update, event: "TOTP の登録を完了", condition: "コードの確認成功", result: "登録済みの表示へ切り替える"}, AccountAuthenticationPages.security) @uses(IdMagic.Authentication.Operations.ConfirmTotpEnrollment) confirmTotp: unknown;
    @transition(#{...update, event: "登録をキャンセル", condition: "登録中", result: "未確定の設定キーを破棄する"}, AccountAuthenticationPages.security) cancelTotp: unknown;
    @transition(#{...update, event: "TOTP を解除", condition: "再認証と解除が成功", result: "登録状態を更新する"}, AccountAuthenticationPages.security) @uses(IdMagic.Authentication.Operations.RemoveTotpFactor) removeTotp: unknown;
    @transition(#{...update, event: "パスキー登録", condition: "再認証と、ブラウザーの認証器での登録が成功", result: "再読込して一覧を更新する"}, AccountAuthenticationPages.security) @uses(IdMagic.Authentication.Operations.StartWebAuthnRegistration, IdMagic.Authentication.Operations.FinishWebAuthnRegistration) registerPasskey: unknown;
    @transition(#{...update, event: "パスキー削除", condition: "再認証と削除が成功", result: "対象の資格情報を一覧から除く"}, AccountAuthenticationPages.security) @uses(IdMagic.Authentication.Operations.RemoveWebAuthnCredential) removePasskey: unknown;
    @transition(#{...update, event: "回復コードを発行・再発行", condition: "再認証が成功", result: "新しいコードを一度だけ表示し、旧コードを置き換える"}, AccountAuthenticationPages.security) @uses(IdMagic.Authentication.Operations.GenerateRecoveryCodes) recovery: unknown;
    @transition(#{...update, event: "回復コードをすべて失効", condition: "再認証が成功", result: "表示中のコードを消し、残数を更新する"}, AccountAuthenticationPages.security) @uses(IdMagic.Authentication.Operations.RevokeRecoveryCodes) revokeRecovery: unknown;
    @transition(#{...update, event: "デバイスの記憶を解除・すべて解除", condition: "再認証が成功", result: "対象を記憶済みデバイス一覧から除く"}, AccountAuthenticationPages.security) @uses(IdMagic.Authentication.Operations.RevokeMyTrustedDevice, IdMagic.Authentication.Operations.RevokeMyTrustedDevices) devices: unknown;
    @transition(#{...update, event: "通知設定を切り替える", condition: "任意の種別で再認証が成功", result: "サーバーが返した通知設定を表示する"}, AccountAuthenticationPages.security) @uses(IdMagic.Authentication.Operations.UpdateMyNotificationPreferences) notifications: unknown;
    @transition(#{...update, event: "外部 ID の連携を解除", condition: "再認証と解除が成功", result: "対象を連携済みの一覧から除き、解除を通知する"}, AccountAuthenticationPages.security) @uses(IdMagic.Authentication.Operations.UnlinkExternalIdentity) unlink: unknown;
    @transition(#{...update, event: "操作", condition: "キャンセル、認証器の拒否、再認証の中止または API の拒否", result: "更新を確定せず、失敗理由を表示する", toState: "error"}, AccountAuthenticationPages.security) failure: unknown;
  }>;

  @page(#{...accountContext, id: "account-activity", name: "ログイン履歴とセッション", entry: "アカウントポータル", purpose: "本人のログイン履歴を確認し不要なセッションを失効させる", content: #["現在と他のセッション、期限、端末情報", "ログインの日時、認証手段、結果"]})
  @category(Category.security)
  activity: PageData<{
    @transition(#{...update, event: "対象のセッションを失効", condition: "再認証と失効が成功", result: "対象を一覧から除く。現在のセッションなら再ログインへ進む"}, AccountAuthenticationPages.activity) @uses(IdMagic.Authentication.Operations.RevokeMySession) revoke: unknown;
    @transition(#{...update, event: "他のセッションをすべて失効", condition: "再認証が成功", result: "現在以外のセッションを一覧から除く"}, AccountAuthenticationPages.activity) @uses(IdMagic.Authentication.Operations.RevokeMyOtherSessions) revokeOthers: unknown;
  }>;

  // 経路は kind を認可トランザクションから決めるため、route を明示する。
  @page(#{...browserContext, id: "mfa-enrollment", name: "認可フロー内の MFA 登録", route: "/mfa-enrollment", entry: "MFA 登録を要求する認可フロー", purpose: "ログインを継続する前に TOTP を登録する", content: #["登録用 QR と設定キー", "確認コード", "登録結果"]})
  @category(Category.signIn)
  enrollment: PageData<{
    @transition(#{...update, event: "登録を開始", condition: "開始要求が成功", result: "QR と設定キーを表示する"}, AccountAuthenticationPages.enrollment) @uses(IdMagic.Authentication.Operations.StartBrowserMfaEnrollment) start: unknown;
    @transition(#{...update, event: "登録を完了", condition: "コードの確認成功", result: "認可トランザクションの次の表示へ進む", toState: "external"}, Destinations.client) @uses(IdMagic.Authentication.Operations.ConfirmBrowserMfaEnrollment) confirm: unknown;
    @transition(#{...update, event: "確認", condition: "コードや登録要求の拒否", result: "登録せずエラーを表示する", toState: "error"}, AccountAuthenticationPages.enrollment) failure: unknown;
  }>;

  // 経路は kind を認可トランザクションから決めるため、route を明示する。
  @page(#{...browserContext, id: "required-password-change", name: "認可フロー内のパスワードの変更", route: "/change_password", entry: "必須操作 update_password を持つ利用者のログイン", purpose: "ログインを継続する前にパスワードを変更する", content: #["現在と新しいパスワード", "パスワードの表示切り替え", "ポリシー違反"]})
  @category(Category.signIn)
  requiredPasswordChange: PageData<{
    @transition(#{...update, event: "変更して続ける", condition: "更新が成功", result: "中断した認可か元の画面へ進む", toState: "external"}, Destinations.client) @uses(IdMagic.Authentication.Operations.ChangeRequiredPassword) save: unknown;
    @transition(#{...update, event: "変更して続ける", condition: "現在のパスワードが違う、ポリシー違反または更新失敗", result: "変更せず理由を表示する", toState: "error"}, AccountAuthenticationPages.requiredPasswordChange) failure: unknown;
    @transition(#{event: "現在のパスワードがわからない"}, AuthenticationPages.forgotPassword) forgot: unknown;
  }>;
}
