package mcp

import (
	"encoding/json"
	"testing"
)

const restDocument = `{
	"openapi": "3.1.0",
	"paths": {
		"/documents/{id}": {
			"parameters": [{"$ref": "#/components/parameters/DocID"}],
			"get": {
				"operationId": "read",
				"parameters": [{"name": "verbose", "in": "query", "schema": {"type": "boolean"}}, {"name": "tag", "in": "query", "schema": {"type": "array", "items": {"type": "string"}}}],
				"responses": {"200": {"description": "ok"}}
			}
		},
		"/documents": {
			"post": {
				"operationId": "create",
				"requestBody": {"required": true, "content": {"application/json": {"schema": {"$ref": "#/components/schemas/Document"}}}},
				"responses": {"200": {"description": "ok"}}
			}
		}
	},
	"components": {
		"parameters": {"DocID": {"name": "id", "in": "path", "required": true, "schema": {"type": "string"}}},
		"schemas": {"Document": {"type": "object", "properties": {"title": {"type": "string"}}, "required": ["title"]}}
	}
}`

func restSelection() RESTConfig {
	return RESTConfig{OpenAPI: restDocument, Tools: []RESTSelection{
		{OperationID: "read", Name: "read_document", Description: "Read a document"},
		{OperationID: "create", Name: "create_document", Description: "Create a document"},
	}}
}

//spec:covers REQ-MCPGATEWAY-023: 文書内参照で宣言した引数と本文を解決し、公開する操作を選ぶ。
func TestRESTCompileResolvesDocumentReferences(t *testing.T) {
	tools, err := restSelection().Compile()
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 2 {
		t.Fatalf("tools = %d", len(tools))
	}
	read := tools[0].Definition()
	properties := read["inputSchema"].(map[string]any)["properties"].(map[string]any)
	for _, name := range []string{"id", "verbose", "tag"} {
		if properties[name] == nil {
			t.Fatalf("missing parameter %s in %v", name, properties)
		}
	}
	required := read["inputSchema"].(map[string]any)["required"].([]string)
	if len(required) != 1 || required[0] != "id" {
		t.Fatalf("required = %v", required)
	}
	create := tools[1].Definition()
	body := create["inputSchema"].(map[string]any)["properties"].(map[string]any)["body"].(map[string]any)
	if body["type"] != "object" {
		t.Fatalf("body schema = %v", body)
	}
}

//spec:covers REQ-MCPGATEWAY-023: 未定義、重複、外部参照、未対応の形式の選択を拒否する。
func TestRESTCompileRejectsInvalidSelections(t *testing.T) {
	documents := map[string]string{
		"external reference": `{"openapi":"3.1.0","paths":{"/a":{"$ref":"https://example.com/x.yaml"}}}`,
		"old version":        `{"openapi":"2.0","paths":{"/a":{"get":{"operationId":"read"}}}}`,
		"not yaml":           ":::",
		"no operation":       `{"openapi":"3.0.3","paths":{"/a":{"get":{"summary":"no id"}}}}`,
		"header parameter":   `{"openapi":"3.1.0","paths":{"/a":{"get":{"operationId":"read","parameters":[{"name":"x","in":"header","schema":{"type":"string"}}]}}}}`,
		"styled parameter":   `{"openapi":"3.1.0","paths":{"/a":{"get":{"operationId":"read","parameters":[{"name":"x","in":"query","style":"form","schema":{"type":"string"}}]}}}}`,
		"object parameter":   `{"openapi":"3.1.0","paths":{"/a":{"get":{"operationId":"read","parameters":[{"name":"x","in":"query","schema":{"type":"object"}}]}}}}`,
		"array path param":   `{"openapi":"3.1.0","paths":{"/a/{x}":{"get":{"operationId":"read","parameters":[{"name":"x","in":"path","required":true,"schema":{"type":"array","items":{"type":"string"}}}]}}}}`,
		"form body":          `{"openapi":"3.1.0","paths":{"/a":{"post":{"operationId":"read","requestBody":{"content":{"application/x-www-form-urlencoded":{"schema":{"type":"object"}}}}}}}}`,
		"unbound path":       `{"openapi":"3.1.0","paths":{"/a/{id}":{"get":{"operationId":"read"}}}}`,
	}
	for name, document := range documents {
		config := RESTConfig{OpenAPI: document, Tools: []RESTSelection{{OperationID: "read", Name: "read", Description: "Read"}}}
		if _, err := config.Compile(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	duplicate := RESTConfig{OpenAPI: restDocument, Tools: []RESTSelection{
		{OperationID: "read", Name: "same", Description: "a"},
		{OperationID: "create", Name: "same", Description: "b"},
	}}
	if _, err := duplicate.Compile(); err == nil {
		t.Error("duplicate tool name: accepted")
	}
	unknown := RESTConfig{OpenAPI: restDocument, Tools: []RESTSelection{{OperationID: "missing", Name: "x", Description: "d"}}}
	if _, err := unknown.Compile(); err == nil {
		t.Error("unknown operation_id: accepted")
	}
}

//spec:covers REQ-MCPGATEWAY-024: 引数をパスとクエリへ符号化し、登録した宛先だけへ要求を構成する。
func TestRESTRequestEncodesArgumentsAndFixesTheDestination(t *testing.T) {
	tools, err := restSelection().Compile()
	if err != nil {
		t.Fatal(err)
	}
	read := tools[0]
	request, err := read.Request("https://api.example/v1/", map[string]json.RawMessage{
		"id": json.RawMessage(`"a b"`), "verbose": json.RawMessage(`true`), "tag": json.RawMessage(`["x","y"]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if request.Method != "GET" || request.URL != "https://api.example/v1/documents/a%20b?tag=x&tag=y&verbose=true" {
		t.Fatalf("request = %s %s", request.Method, request.URL)
	}
	if len(request.Body) != 0 || request.Headers.Get("Content-Type") != "" {
		t.Fatalf("GET carried a body: %v", request.Headers)
	}
	create := tools[1]
	post, err := create.Request("https://api.example/v1", map[string]json.RawMessage{"body": json.RawMessage(`{"title":"t"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if post.Method != "POST" || post.URL != "https://api.example/v1/documents" || post.Headers.Get("Content-Type") != "application/json" || string(post.Body) != `{"title":"t"}` {
		t.Fatalf("post = %s %s %s", post.Method, post.URL, post.Body)
	}
}

//spec:covers REQ-MCPGATEWAY-024: 引数が宛先やパスの構造を変えないように拒否し、基底 URL は固定の HTTPS に限る。
func TestRESTRequestRejectsEscapesAndBadDestinations(t *testing.T) {
	tools, err := restSelection().Compile()
	if err != nil {
		t.Fatal(err)
	}
	read := tools[0]
	for name, id := range map[string]string{
		"traversal": "..", "slash": "a/b", "encoded escape": "a%2fb", "empty": "",
	} {
		if _, err := read.Request("https://api.example", map[string]json.RawMessage{"id": json.RawMessage(`"` + id + `"`)}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for name, base := range map[string]string{
		"http": "http://api.example", "with query": "https://api.example/?x=1", "with userinfo": "https://u@api.example",
	} {
		if _, err := read.Request(base, map[string]json.RawMessage{"id": json.RawMessage(`"a"`)}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := read.Request("https://api.example", map[string]json.RawMessage{"id": json.RawMessage(`"a"`), "extra": json.RawMessage(`1`)}); err == nil {
		t.Error("extra argument: accepted")
	}
	if _, err := read.Request("https://api.example", map[string]json.RawMessage{"id": json.RawMessage(`1`)}); err == nil {
		t.Error("wrong argument type: accepted")
	}
}
