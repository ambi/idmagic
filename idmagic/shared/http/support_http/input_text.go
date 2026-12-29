package support_http

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/labstack/echo/v5"
)

// InputTextMiddleware は、経路、クエリ、フォーム、JSON の文字列に NUL 文字か不正な UTF-8 を
// 含む要求を、ハンドラーへ渡さずに 400 で拒否する (REQ-SYSTEM-041)。PostgreSQL の text と
// jsonb はどちらも保存も照会もできないので、通すと照会の段階で 500 になる。解析できない
// 本文は、形式の誤りを各ハンドラーが自分のエラー形式で返せるように、そのまま渡す。
func InputTextMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		request := c.Request()
		if !validText(request.URL.Path) || !validEncoded(request.URL.RawQuery) {
			return writeInvalidInput(c)
		}
		mediaType, _, _ := mime.ParseMediaType(request.Header.Get("Content-Type"))
		isForm := mediaType == "application/x-www-form-urlencoded"
		isJSON := mediaType == "application/json" || strings.HasSuffix(mediaType, "+json")
		if request.Body == nil || (!isForm && !isJSON) {
			return next(c)
		}
		body, err := io.ReadAll(request.Body)
		if err != nil {
			// 本文の上限の超過は、BodyLimit が返すエラーをそのまま伝えて 413 にする。
			return err
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
		if (isForm && !validEncoded(string(body))) || (isJSON && !validJSONText(body)) {
			return writeInvalidInput(c)
		}
		return next(c)
	}
}

func validText(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

// validEncoded は、クエリとフォームの percent encoding を復号した名前と値を確かめる。
// 復号できない組は url.ParseQuery が捨てるので、ハンドラーにも届かない。
func validEncoded(encoded string) bool {
	values, _ := url.ParseQuery(encoded)
	for name, entries := range values {
		if !validText(name) {
			return false
		}
		for _, entry := range entries {
			if !validText(entry) {
				return false
			}
		}
	}
	return true
}

func validJSONText(body []byte) bool {
	// JSON のデコーダーは不正な UTF-8 を U+FFFD に置き換えるので、復号の前に確かめる。
	if !utf8.Valid(body) {
		return false
	}
	// NUL 文字は JSON では \u0000 とだけ書ける。含まなければ解析し直さない。
	if !bytes.Contains(body, []byte(`\u0000`)) {
		return true
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) || err != nil {
			return true
		}
		if text, ok := token.(string); ok && !validText(text) {
			return false
		}
	}
}

func writeInvalidInput(c *echo.Context) error {
	const detail = "Text must be valid UTF-8 and must not contain the NUL character."
	path := c.Request().URL.Path
	switch {
	case strings.Contains(path, "/scim/"):
		return NoStoreJSON(c, http.StatusBadRequest, map[string]any{
			"schemas":  []string{"urn:ietf:params:scim:api:messages:2.0:Error"},
			"status":   strconv.Itoa(http.StatusBadRequest),
			"scimType": "invalidValue", "detail": detail,
		})
	case strings.Contains(path, "/api/"):
		return WriteProblem(c, http.StatusBadRequest, "invalid_request", detail)
	default:
		// プロトコルのエンドポイントは RFC 6749 の形で返す。
		return NoStoreJSON(c, http.StatusBadRequest, map[string]string{
			"error": "invalid_request", "error_description": detail,
		})
	}
}
