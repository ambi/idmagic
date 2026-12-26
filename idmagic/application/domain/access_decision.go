package domain

// ApplicationAccessDecision は、フェデレーションの開始を Application の割り当てとサインイン
// ポリシーで判定した結果である。OAuth2、Saml、WsFederation の開始経路が読む。
type ApplicationAccessDecision struct {
	Allowed        bool
	StepUpRequired bool
	ApplicationID  string
	Reason         string
	// TrustedDeviceAllowed は、実効ポリシーが記憶済みの信頼済みデバイスによる MFA の
	// 充足を認めるかどうか。StepUpRequired のときだけ意味を持ち、false なら
	// 呼び出し側は cookie を見ずに本物の第二要素を要求する。
	TrustedDeviceAllowed bool
	// EnrollmentAllowed は、第二要素を登録していない利用者に、その場で MFA の登録を始めさせて
	// よいかどうか。StepUpRequired のときだけ意味を持つ。サインインのリスクの規則が追加の認証を
	// 求めたときは false で、呼び出し側は登録を始めずに拒否する (REQ-APPLICATION-016)。
	EnrollmentAllowed bool
	// PasswordChangeRequired は、認証強度は足りているが、利用者のリスクを解消するパスワードの変更が
	// 残っていること。変更の画面へ送れない経路は、Allowed が false なのでそのまま拒否する。
	PasswordChangeRequired bool
}
