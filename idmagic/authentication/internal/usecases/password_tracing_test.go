package usecases_test

import (
	"strings"
	"testing"

	"go.opentelemetry.io/otel"

	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	"github.com/ambi/idmagic/idmagic/shared/observability/testing_tracing"
)

//spec:covers REQ-SYSTEM-039: パスワード認証を、要求のスパンの子にする。
//spec:covers REQ-SYSTEM-040: 認証の成否にかかわらず、利用者名、パスワード、IP アドレスをスパンに含めない。
func TestAuthenticatePasswordRecordsASpanWithoutIdentity(t *testing.T) {
	const password = "correct-password"
	for name, attempted := range map[string]string{"succeeds": password, "refused": "wrong-password"} {
		t.Run(name, func(t *testing.T) {
			recorder := testing_tracing.Start(t)
			p, ctx := passwordFixture(t, password, 0, nil)
			ctx, request := otel.Tracer("test").Start(ctx, "request")
			outcome, err := p.AuthenticatePassword(ctx, signinports.PasswordAttempt{
				Username: "alice", Password: attempted, ClientIP: "203.0.113.9",
			})
			request.End()
			if err != nil || (outcome.User != nil) != (attempted == password) {
				t.Fatalf("outcome=%+v err=%v", outcome, err)
			}
			span := recorder.One(t, "authentication.password")
			if span.Parent().SpanID() != request.SpanContext().SpanID() {
				t.Errorf("the span is not a child of the request:\n%s", recorder.Dump())
			}
			for _, forbidden := range []string{"alice", "user-1", attempted, "203.0.113.9"} {
				if strings.Contains(recorder.Dump(), forbidden) {
					t.Errorf("spans contain %q:\n%s", forbidden, recorder.Dump())
				}
			}
		})
	}
}
