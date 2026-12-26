package support_http

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode"

	"github.com/ambi/idmagic/backend/shared/logging"
	"github.com/ambi/idmagic/backend/shared/textlimit"
	"github.com/labstack/echo/v5"
)

func TestErrorHandler_FallbackWritesProblemDetailsForHTTPError(t *testing.T) {
	e := echo.New()
	e.HTTPErrorHandler = ErrorHandler(nil, nil)
	e.GET("/probe", func(c *echo.Context) error {
		return echo.NewHTTPError(http.StatusNotFound, "no such widget")
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", http.NoBody))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if ct := rec.Header().Get("Content-Type"); ct != ProblemContentType {
		t.Fatalf("Content-Type = %q, want %q", ct, ProblemContentType)
	}
	var body Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body: %v (body=%s)", err, rec.Body.String())
	}
	if body.Status != http.StatusNotFound {
		t.Errorf("status field = %d, want %d", body.Status, http.StatusNotFound)
	}
	if body.Detail != "no such widget" {
		t.Errorf("detail = %q, want %q", body.Detail, "no such widget")
	}
	if body.Type != "urn:idmagic:error:not_found" {
		t.Errorf("type = %q, want %q", body.Type, "urn:idmagic:error:not_found")
	}
}

//spec:covers REQ-SYSTEM-023: エラーコードのない失敗を 500 と internal_server_error で返し、元のエラーの文を本文へ写さない。
func TestErrorHandler_FallbackWritesProblemDetailsForPlainError(t *testing.T) {
	e := echo.New()
	e.HTTPErrorHandler = ErrorHandler(nil, nil)
	e.GET("/probe", func(c *echo.Context) error {
		return errors.New("boom: dial tcp 10.0.0.5:5432")
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", http.NoBody))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if ct := rec.Header().Get("Content-Type"); ct != ProblemContentType {
		t.Fatalf("Content-Type = %q, want %q", ct, ProblemContentType)
	}
	var body Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body: %v (body=%s)", err, rec.Body.String())
	}
	if body.Detail != http.StatusText(http.StatusInternalServerError) {
		t.Errorf("detail = %q, want status text %q", body.Detail, http.StatusText(http.StatusInternalServerError))
	}
	if body.Type != "urn:idmagic:error:internal_server_error" {
		t.Errorf("type = %q, want urn:idmagic:error:internal_server_error", body.Type)
	}
	if strings.Contains(rec.Body.String(), "10.0.0.5") {
		t.Errorf("body discloses the original error: %s", rec.Body.String())
	}
}

//spec:covers REQ-SYSTEM-023: HTTPError に内部障害が包まれても、5xx の文面は公開しない。
func TestErrorHandlerDoesNotDiscloseServerHTTPError(t *testing.T) {
	for _, status := range []int{http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable} {
		e := echo.New()
		e.HTTPErrorHandler = ErrorHandler(nil, nil)
		e.GET("/probe", func(c *echo.Context) error {
			return echo.NewHTTPError(status, "database refresh_tokens failed at 10.0.0.5:5432")
		})
		response := httptest.NewRecorder()
		e.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/probe", http.NoBody))
		var problem Problem
		if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
			t.Fatal(err)
		}
		if response.Code != status || problem.Detail != http.StatusText(status) || strings.Contains(response.Body.String(), "refresh_tokens") {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	}
}

//spec:covers REQ-SYSTEM-023: 公開しない原因はサーバー側に相関 ID とともに残す。
func TestInternalErrorIsLoggedWithRequestID(t *testing.T) {
	var logs bytes.Buffer
	e := echo.New()
	e.HTTPErrorHandler = ErrorHandler(logging.New(&logs, slog.LevelError, "test", ""), nil)
	e.GET("/probe", func(c *echo.Context) error {
		return errors.New("private-marker: database failure")
	})
	request := httptest.NewRequest(http.MethodGet, "/probe", http.NoBody)
	request = request.WithContext(logging.ContextWithRequestID(request.Context(), "request-42"))
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	if !strings.Contains(logs.String(), "private-marker") || !strings.Contains(logs.String(), "request-42") {
		t.Fatalf("diagnostic log=%s", logs.String())
	}
	if strings.Contains(response.Body.String(), "private-marker") || !strings.Contains(response.Body.String(), "request-42") {
		t.Fatalf("public response=%s", response.Body.String())
	}
}

//spec:covers REQ-SYSTEM-028: 文字列長の違反を 422 と field_length_exceeded で返し、detail にフィールド名と上限を示す。
func TestErrorHandlerWritesFieldLengthViolationAs422(t *testing.T) {
	e := echo.New()
	e.HTTPErrorHandler = ErrorHandler(nil, nil)
	e.POST("/probe", func(c *echo.Context) error {
		return textlimit.CheckMaxChars("display_name", strings.Repeat("あ", 201), 200)
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/probe", http.NoBody))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
	}
	var body Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body: %v (body=%s)", err, rec.Body.String())
	}
	if body.Type != "urn:idmagic:error:field_length_exceeded" {
		t.Errorf("type = %q, want urn:idmagic:error:field_length_exceeded", body.Type)
	}
	if !strings.Contains(body.Detail, "display_name") || !strings.Contains(body.Detail, "200") {
		t.Errorf("detail = %q, want the field name and the limit", body.Detail)
	}
}

func TestErrorHandler_QuotaExceededWritesProblemDetails422(t *testing.T) {
	e := echo.New()
	e.HTTPErrorHandler = ErrorHandler(nil, nil)
	e.GET("/probe", func(c *echo.Context) error {
		return &fakeQuotaExceeded{resource: "users", tenantID: "tenant-1"}
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", http.NoBody))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
	}
	if ct := rec.Header().Get("Content-Type"); ct != ProblemContentType {
		t.Fatalf("Content-Type = %q, want %q", ct, ProblemContentType)
	}
	var body Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body: %v (body=%s)", err, rec.Body.String())
	}
	if body.Type != "urn:idmagic:error:quota_exceeded" {
		t.Errorf("type = %q, want %q", body.Type, "urn:idmagic:error:quota_exceeded")
	}
}

//spec:covers REQ-APPLICATION-003, EX-APPLICATION-003-02: account API まで届いた別 realm 向けトークンの検証失敗を 401 invalid_token として公開する。
func TestErrorHandlerWritesInvalidTokenAsUnauthorized(t *testing.T) {
	e := echo.New()
	e.HTTPErrorHandler = ErrorHandler(nil, nil)
	e.GET("/probe", func(c *echo.Context) error {
		return &InvalidTokenError{}
	})

	recorder := httptest.NewRecorder()
	e.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/probe", http.NoBody))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want %d; body=%s", recorder.Code, http.StatusUnauthorized, recorder.Body.String())
	}
	var problem Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Type != "urn:idmagic:error:invalid_token" {
		t.Fatalf("problem type=%q, want invalid_token", problem.Type)
	}
	if challenge := recorder.Header().Get("WWW-Authenticate"); challenge != `Bearer error="invalid_token"` {
		t.Fatalf("WWW-Authenticate=%q, want invalid_token challenge", challenge)
	}
}

// 未知の内部エラーは、ステータスとエラーコードを保ったまま英語の本文を返す。「英語である」
// ことを機械で読む方法は 1 つしかない。人が読む文が非 ASCII を含まないことである。
//
// 元のエラー文を日本語で与えているのは、本文がそれを写していないことを同時に読むためである。
// 写す実装は、ロケールに関係なく利用者へ内部の文を出し、UI の辞書からは直せない。
// UI が翻訳できるのは stable なエラーコードだけであり (REQ-SYSTEM-011)、`detail` は
// そのまま表示される。
//
//spec:covers EX-SYSTEM-013-01: 未知の内部エラーがステータスとエラーコードを保ち、元のエラー文を写さずに英語の本文を返すこと。
func TestErrorHandlerKeepsUnknownErrorTextEnglish(t *testing.T) {
	e := echo.New()
	e.HTTPErrorHandler = ErrorHandler(nil, nil)
	e.GET("/probe", func(c *echo.Context) error {
		return errors.New("予期しない内部エラー")
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", http.NoBody))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	var body Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body: %v (body=%s)", err, rec.Body.String())
	}
	if body.Type != "urn:idmagic:error:internal_server_error" {
		t.Errorf("type = %q, want %q", body.Type, "urn:idmagic:error:internal_server_error")
	}
	if body.Status != http.StatusInternalServerError {
		t.Errorf("status field = %d, want %d", body.Status, http.StatusInternalServerError)
	}
	for field, value := range map[string]string{"title": body.Title, "detail": body.Detail} {
		if value == "" {
			t.Errorf("%s is empty; there is no human-readable text to be in English", field)
			continue
		}
		if !isASCII(value) {
			t.Errorf("%s = %q, want English text with no non-ASCII rune", field, value)
		}
	}
}

// isASCII は、人が読む文が非 ASCII を含まないことを判定する。
func isASCII(value string) bool {
	for _, r := range value {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

type fakeQuotaExceeded struct {
	resource string
	tenantID string
}

func (e *fakeQuotaExceeded) Error() string         { return "quota exceeded for " + e.resource }
func (e *fakeQuotaExceeded) IsQuotaExceeded() bool { return true }
func (e *fakeQuotaExceeded) GetResource() string   { return e.resource }
func (e *fakeQuotaExceeded) GetTenantID() string   { return e.tenantID }
