package main

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/observability/testing_tracing"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

// runServerUntil は、正式な入口の Run を PostgreSQL の上で起動し、requests の後に SIGTERM で止める。
func runServerUntil(t *testing.T, observability string, requests func(base string)) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	env := cleartexttest.StaticEnv(t)
	env["PERSISTENCE"], env["DATABASE_URL"] = "postgres", pgtest.Require(t).Config().ConnString()
	env["KEY_PROVIDER"], env["ADDR"] = "local", address
	env["OBSERVABILITY"], env["DRAIN_GRACE_PERIOD_SECONDS"] = observability, "0"
	for key, value := range env {
		t.Setenv(key, value)
	}
	done := make(chan error, 1)
	go func() { done <- Run() }()
	base := "http://" + address
	deadline := time.Now().Add(30 * time.Second)
	for {
		response, err := http.Get(base + "/readyz")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				break
			}
		}
		select {
		case err := <-done:
			t.Fatalf("the server stopped before it was ready: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("the server did not become ready")
		}
	}
	requests(base)
	// 要求を送っていない接続が残ると、サーバーは終了のときに 5 秒待つ。
	http.DefaultClient.CloseIdleConnections()
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil && !strings.Contains(err.Error(), "context canceled") {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the server did not stop")
	}
}

//spec:covers REQ-SYSTEM-039: 正式な API は otel のときだけスパンを送り、リモート親の要求、トークン発行、PostgreSQL を一つのトレースにし、終了時に残りを送信する。
//spec:covers REQ-SYSTEM-040: 要求に含まれるクライアント ID、シークレット、テナントのパスをスパンに含めない。
func TestRunExportsRequestTracesOnlyWithOtel(t *testing.T) {
	for _, observability := range []string{"noop", "otel"} {
		t.Run(observability, func(t *testing.T) {
			collector := testing_tracing.StartCollector(t)
			runServerUntil(t, observability, func(base string) {
				form := url.Values{"grant_type": {"client_credentials"}, "client_id": {"secret-client"}, "client_secret": {"secret-value"}}
				request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+"/realms/default/token?q=secret-query", strings.NewReader(form.Encode()))
				if err != nil {
					t.Fatal(err)
				}
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				request.Header.Set("Traceparent", "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01")
				response, err := http.DefaultClient.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = response.Body.Close() }()
				body, _ := io.ReadAll(response.Body)
				if response.StatusCode != http.StatusUnauthorized && response.StatusCode != http.StatusBadRequest {
					t.Fatalf("status = %d body = %s", response.StatusCode, body)
				}
			})
			if observability == "noop" {
				if spans := collector.Named(""); len(spans) != 0 {
					t.Fatalf("noop exported:\n%s", collector.Dump())
				}
				return
			}
			servers := collector.Named("POST /realms/")
			if len(servers) != 1 || servers[0].Service != "idmagic" || servers[0].TraceID() != "0af7651916cd43dd8448eb211c80319c" {
				t.Fatalf("server spans:\n%s", collector.Dump())
			}
			issues := collector.Named("oauth2.issue_token")
			if len(issues) != 1 || issues[0].TraceID() != servers[0].TraceID() || len(collector.ChildrenOf(issues[0])) == 0 {
				t.Errorf("token issuance is not between the request and PostgreSQL:\n%s", collector.Dump())
			}
			if probes := collector.Named("GET /readyz"); len(probes) != 0 {
				t.Errorf("probes recorded %d spans", len(probes))
			}
			for _, forbidden := range []string{"secret", "/realms/default"} {
				if strings.Contains(collector.Dump(), forbidden) {
					t.Errorf("spans contain %q:\n%s", forbidden, collector.Dump())
				}
			}
		})
	}
}

//spec:covers REQ-SYSTEM-040: コレクターへ接続できなくても、API は要求に答え、正常に終わる。
func TestRunWithoutACollectorStillServesRequests(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	// 送信の再試行を短く打ち切り、終了時の送信の期限まで待たない。
	t.Setenv("OTEL_BSP_EXPORT_TIMEOUT", "200")
	t.Setenv("OTEL_BSP_SCHEDULE_DELAY", "10")
	runServerUntil(t, "otel", func(base string) {
		for range 3 {
			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/realms/default/.well-known/openid-configuration", http.NoBody)
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if response.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", response.StatusCode)
			}
		}
	})
}
