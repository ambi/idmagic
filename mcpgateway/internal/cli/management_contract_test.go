package cli_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

const managementAPI = "/t/{tenant}/admin/api/"

// managementContract は、管理 API の「メソッド 経路 状態コード」ごとの応答のスキーマである。本文のない応答は nil になる。
var managementContract = sync.OnceValues(func() (map[string]*jsonschema.Resolved, error) {
	raw, err := os.ReadFile("../../../spec/mcpgateway/generated/openapi/mcpgateway.openapi.json")
	if err != nil {
		return nil, err
	}
	// スキーマだけで参照を解決できるように、共有の定義を JSON Schema の場所へ移す。
	raw = []byte(strings.ReplaceAll(string(raw), "#/components/schemas/", "#/$defs/"))
	var document struct {
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Content map[string]struct {
					Schema jsonschema.Schema `json:"schema"`
				} `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
		Components struct {
			Schemas map[string]*jsonschema.Schema `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	responses := map[string]*jsonschema.Resolved{}
	for path, methods := range document.Paths {
		for method, operation := range methods {
			for status, response := range operation.Responses {
				key := strings.ToUpper(method) + " " + strings.TrimPrefix(path, managementAPI) + " " + status
				responses[key] = nil
				if body, ok := response.Content["application/json"]; ok {
					root := &jsonschema.Schema{Ref: body.Schema.Ref, Defs: document.Components.Schemas}
					if responses[key], err = root.CloneSchemas().Resolve(nil); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	return responses, nil
})

// requireContract は、応答が契約の宣言した状態コードと形であることを確かめる。
func requireContract(t *testing.T, method, path string, w *httptest.ResponseRecorder) {
	t.Helper()
	responses, err := managementContract()
	if err != nil {
		t.Fatalf("management contract: %v", err)
	}
	for _, collection := range []struct{ prefix, parameter string }{{"connectors/", "{id}"}, {"connections/", "{user}"}} {
		if strings.HasPrefix(path, collection.prefix) && path != "connectors/discovered" {
			path = collection.prefix + collection.parameter
		}
	}
	key := method + " " + path + " " + strconv.Itoa(w.Code)
	expected, declared := responses[key]
	if !declared {
		t.Fatalf("%s is not declared in the contract: %s", key, w.Body)
	}
	if expected == nil {
		if w.Body.Len() != 0 {
			t.Fatalf("%s must have no body: %s", key, w.Body)
		}
		return
	}
	var body any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	if err := expected.Validate(body); err != nil {
		t.Fatalf("%s does not match the contract: %v\n%s", key, err, w.Body)
	}
	if w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%s: content type %q", key, w.Header().Get("Content-Type"))
	}
}
