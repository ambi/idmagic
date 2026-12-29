package usecases

import (
	"errors"
	"slices"
	"testing"
)

// 外部の照合を設定していない構成（BreachedPasswordChecker が無い）でも、推測しやすいパスワードを拒否する。
//
//spec:covers REQ-AUTHENTICATION-010, EX-AUTHENTICATION-010-04, EX-AUTHENTICATION-010-05: ユーザー名か製品名を含むパスワードを contains_identifier、同梱の辞書にあるパスワードを common として、大文字と小文字を区別せずに拒否し、パスワードを変えないこと。
func TestChangePasswordRejectsGuessablePasswords(t *testing.T) {
	for name, tc := range map[string]struct {
		password string
		want     PasswordPolicyViolation
	}{
		"ユーザー名を含む":      {"river-ALICE-stone-42", "contains_identifier"},
		"製品名を含む":        {"river-IdMagic-stone-42", "contains_identifier"},
		"辞書にある":         {"1qaz2wsx3edc", "common"},
		"辞書の語の大文字小文字違い": {"1QAZ2wsx3EDC", "common"},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newStandardsFixture(t, "alice", PasswordPolicySnapshot{})
			err := fixture.change(t, tc.password)
			var policy *PasswordPolicyError
			if !errors.As(err, &policy) || !slices.Contains(policy.Violations, tc.want) {
				t.Fatalf("error=%v, want violation %q", err, tc.want)
			}
			// 拒否の後も、同じ現在のパスワードで正しい変更ができる。
			if err := fixture.change(t, "river-basalt-stone-42"); err != nil {
				t.Fatalf("拒否がパスワードを変えた: %v", err)
			}
		})
	}
}
