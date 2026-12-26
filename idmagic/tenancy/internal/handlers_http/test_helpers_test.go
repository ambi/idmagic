package handlers_http_test

import (
	"context"
	"net/http"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
)

type fakeAuthnResolver struct {
	ctx *authdomain.AuthenticationContext
}

func (f *fakeAuthnResolver) Resolve(_ context.Context, _ authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return f.ctx, nil
}

// browserCSRF は、パス形式のテナントへのブラウザーの要求が提示する double-submit の CSRF
// トークンと Cookie の組を返す。照合は Cookie とヘッダーを比べるだけなので、トークンを発行する
// Authentication の経路を組み立てずに組を作る。
func browserCSRF() (string, *http.Cookie) {
	const token = "tenancy-csrf-token"
	return token, &http.Cookie{Name: support.CSRFCookie, Value: token}
}
