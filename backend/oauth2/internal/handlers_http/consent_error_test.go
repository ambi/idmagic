package handlers_http

import (
	"errors"
	"fmt"
	"testing"

	consentusecases "github.com/ambi/idmagic/backend/oauth2/internal/consent/usecases"
)

// consentMissing は同意の不在だけを分類し、ほかのエラーは操作が共通のエラーハンドラーへ返す。
func TestConsentMissingClassifiesOnlyTheMissingConsent(t *testing.T) {
	if _, ok := consentMissing(fmt.Errorf("revoke: %w", consentusecases.ErrConsentNotFound)); !ok {
		t.Fatal("a wrapped ErrConsentNotFound was not classified as missing")
	}
	if _, ok := consentMissing(errors.New("boom")); ok {
		t.Fatal("an unrelated error was classified as missing")
	}
}
