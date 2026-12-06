package handlers_http_test

import (
	"net/http"
	"testing"
	"time"
)

// 409 を書けるのは、操作の型 StartTotpEnrollment が 409 を宣言しているときだけである。
// このテストは、型付きの応答へ移した変換が 409 の分岐を落とさないことを固定する。
//
//spec:covers REQ-AUTHENTICATION-018: TOTP を登録済みの User が本人の API で登録を始めると、409 と mfa_already_enrolled で拒否する。
func TestStartTotpEnrollmentRefusesEnrolledUser_REQ_AUTHENTICATION_018(t *testing.T) {
	e, store, _ := newStepUpServer(t)
	session := seedSession(t, store, "sess-enrolled", time.Now())

	rec := postAccount(t, e, "/realms/default/api/account/v1/mfa/totp/enroll/start", session, map[string]any{})

	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s, want 409", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "mfa_already_enrolled" {
		t.Fatalf("error=%q, want mfa_already_enrolled", code)
	}
}
