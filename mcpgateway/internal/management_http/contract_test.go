package management_http

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type schema struct {
	Ref                  string            `json:"$ref"`
	Type                 string            `json:"type"`
	Properties           map[string]schema `json:"properties"`
	Required             []string          `json:"required"`
	Items                *schema           `json:"items"`
	AdditionalProperties *schema           `json:"additionalProperties"`
	AnyOf                []schema          `json:"anyOf"`
}

type content struct {
	Content map[string]struct {
		Schema schema `json:"schema"`
	} `json:"content"`
}

func (c content) schema() *schema {
	if body, ok := c.Content["application/json"]; ok {
		return &body.Schema
	}
	return nil
}

type contract struct {
	Paths map[string]map[string]struct {
		RequestBody content            `json:"requestBody"`
		Responses   map[string]content `json:"responses"`
	} `json:"paths"`
	Components struct {
		Schemas map[string]schema `json:"schemas"`
	} `json:"components"`
}

func readContract(t *testing.T) contract {
	t.Helper()
	raw, err := os.ReadFile("../../../spec/mcpgateway/generated/openapi/mcpgateway.openapi.json")
	if err != nil {
		t.Fatalf("run mise run compile-spec first: %v", err)
	}
	var document contract
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return document
}

// TestOperationsMatchTheContract は、操作の表と契約の、経路、状態コード、本文の形を両方向に照合する。
func TestOperationsMatchTheContract(t *testing.T) {
	document := readContract(t)
	implemented := map[string]operation{}
	for _, o := range operations() {
		implemented[o.method+" /t/{tenant}/admin/api/"+o.path] = o
	}
	for path, methods := range document.Paths {
		for method, declared := range methods {
			key := strings.ToUpper(method) + " " + path
			o, ok := implemented[key]
			if !ok {
				t.Errorf("%s is declared but not implemented", key)
				continue
			}
			delete(implemented, key)
			var want []string
			for _, status := range o.statuses() {
				want = append(want, strconv.Itoa(status))
			}
			if got := slices.Sorted(maps.Keys(declared.Responses)); !slices.Equal(got, want) {
				t.Errorf("%s declares the statuses %v, but the implementation returns %v", key, got, want)
			}
			for _, difference := range document.compare(key+" request", o.request, declared.RequestBody.schema()) {
				t.Error(difference)
			}
			for status, response := range declared.Responses {
				body := reflect.TypeFor[errorDocument]()
				if status == strconv.Itoa(o.success) {
					body = o.response
				}
				for _, difference := range document.compare(key+" "+status, body, response.schema()) {
					t.Error(difference)
				}
			}
		}
	}
	for key := range implemented {
		t.Errorf("%s is implemented but not declared in spec/mcpgateway", key)
	}
}

// compare は Go の型が読み書きする JSON の形と、宣言した形の違いを返す。値の集合と null は、応答を検証する
// E2E テストが確かめる。
func (c contract) compare(at string, body reflect.Type, declared *schema) []string {
	if body == nil || declared == nil {
		if (body == nil) != (declared == nil) {
			return []string{fmt.Sprintf("%s: body type is %v, declared=%t", at, body, declared != nil)}
		}
		return nil
	}
	for body.Kind() == reflect.Pointer {
		body = body.Elem()
	}
	resolved := *declared
	for resolved.Ref != "" || len(resolved.AnyOf) != 0 {
		if resolved.Ref != "" {
			resolved = c.Components.Schemas[strings.TrimPrefix(resolved.Ref, "#/components/schemas/")]
			continue
		}
		options := slices.DeleteFunc(slices.Clone(resolved.AnyOf), func(option schema) bool { return option.Type == "null" })
		if len(options) != 1 {
			return []string{at + ": only a nullable union is supported"}
		}
		resolved = options[0]
	}
	if kind := jsonType(body); kind != resolved.Type {
		return []string{fmt.Sprintf("%s: %v is written as %s, declared as %q", at, body, kind, resolved.Type)}
	}
	switch {
	case resolved.Type == "array":
		return c.compare(at+"[]", body.Elem(), resolved.Items)
	case body.Kind() == reflect.Map:
		return c.compare(at+"{}", body.Elem(), resolved.AdditionalProperties)
	case resolved.Type != "object":
		return nil
	}
	var differences []string
	fields := map[string]bool{}
	for _, field := range reflect.VisibleFields(body) {
		name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
		if field.Anonymous || !field.IsExported() || name == "-" {
			continue
		}
		fields[name] = true
		property, ok := resolved.Properties[name]
		if !ok {
			differences = append(differences, fmt.Sprintf("%s.%s is not declared", at, name))
			continue
		}
		if required := !strings.Contains(options, "omitempty"); required != slices.Contains(resolved.Required, name) {
			differences = append(differences, fmt.Sprintf("%s.%s: always present=%t, but declared required=%t", at, name, required, !required))
		}
		differences = append(differences, c.compare(at+"."+name, field.Type, &property)...)
	}
	for name := range resolved.Properties {
		if !fields[name] {
			differences = append(differences, fmt.Sprintf("%s.%s is declared but %v has no such field", at, name, body))
		}
	}
	return differences
}

func jsonType(t reflect.Type) string {
	switch t.Kind() { //nolint:exhaustive // 残りの種類は契約に現れず、宣言した型と一致しない。
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int32, reflect.Int64:
		return "integer"
	case reflect.Slice:
		return "array"
	case reflect.Struct:
		if t == reflect.TypeFor[time.Time]() {
			return "string"
		}
		return "object"
	case reflect.Map:
		return "object"
	}
	return t.Kind().String()
}
