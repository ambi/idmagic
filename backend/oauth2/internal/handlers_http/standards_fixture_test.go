package handlers_http_test

// 組み立て地点から OAuth2 の HTTP のテストへ移した標準準拠の具体例が共有する、ブラウザーの
// クライアント、JSON の要求、イベントの記録である。

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"sync"
	"testing"

	"github.com/ambi/idmagic/backend/shared/spec"
)

func browserClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func getJSON[T any](t *testing.T, client *http.Client, target string) T {
	t.Helper()
	resp, err := client.Get(target)
	if err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET %s status=%d body=%s", target, resp.StatusCode, body)
	}
	if resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("GET %s content-type=%q, want application/json", target, resp.Header.Get("Content-Type"))
	}
	var result T
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode %s: %v", target, err)
	}
	return result
}

func postJSON[T any](
	t *testing.T,
	client *http.Client,
	target, csrf string,
	payload any,
) T {
	t.Helper()
	body := mustJSONBytes(t, payload)
	req, _ := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", csrf)
	req.Header.Set("Origin", "http://test")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", target, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		responseBody, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST %s status=%d body=%s", target, resp.StatusCode, responseBody)
	}
	if resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("POST %s content-type=%q, want application/json", target, resp.Header.Get("Content-Type"))
	}
	var result T
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode %s: %v", target, err)
	}
	return result
}

func mustJSONBytes(t *testing.T, value any) []byte {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// eventRecorder は Register が配る Emit を受けて、発行されたイベント型を順に覚える。
// スタックは httptest.Server 越しに動くので、記録は排他しないと data race になる。
type eventRecorder struct {
	mu    sync.Mutex
	types []string
}

func (r *eventRecorder) record(event spec.DomainEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.types = append(r.types, event.EventType())
}

func (r *eventRecorder) emitted() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.types...)
}

// assertEmitted は、名指したイベント型がすべて発行されていることを確かめる。
func (r *eventRecorder) assertEmitted(t *testing.T, eventTypes ...string) {
	t.Helper()
	emitted := r.emitted()
	for _, want := range eventTypes {
		if !slices.Contains(emitted, want) {
			t.Fatalf("%s が発行されていない: %v", want, emitted)
		}
	}
}

// authTransaction は `/api/auth/transaction` が返す認可トランザクションである。
type authTransaction struct {
	Kind              string `json:"kind"`
	CSRFToken         string `json:"csrf_token"`
	CanRememberDevice bool   `json:"can_remember_device"`
}

func readBody(t *testing.T, response *http.Response) string {
	t.Helper()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(body)
}
