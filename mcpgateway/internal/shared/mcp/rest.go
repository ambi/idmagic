package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/goccy/go-yaml"
	"github.com/google/jsonschema-go/jsonschema"
)

// RESTConfig は OpenAPI の操作から明示的に公開するツールを選ぶ設定である。
type RESTConfig struct {
	OpenAPI string          `json:"openapi" yaml:"openapi"`
	Tools   []RESTSelection `json:"tools" yaml:"tools"`
}

type RESTSelection struct {
	OperationID string `json:"operation_id" yaml:"operation_id"`
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description" yaml:"description"`
}

type restParameter struct {
	name, location string
	array          bool
}

// RESTTool は登録の検証を通った REST 操作である。
type RESTTool struct {
	Name, Description string
	method, template  string
	parameters        []restParameter
	hasBody           bool
	schema            map[string]any
	validator         *jsonschema.Resolved
}

func (t RESTTool) Definition() map[string]any {
	return map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.schema}
}

// RESTRequest は資格情報を持たない、登録済みの操作への要求である。
type RESTRequest struct {
	Method, URL string
	Headers     http.Header
	Body        []byte
}

func (c RESTConfig) Compile() ([]RESTTool, error) {
	if c.OpenAPI == "" || len(c.OpenAPI) > 256<<10 || len(c.Tools) == 0 || len(c.Tools) > 200 {
		return nil, errors.New("invalid OpenAPI document size or tool count")
	}
	raw, err := yaml.YAMLToJSON([]byte(c.OpenAPI))
	if err != nil || len(raw) > 1<<20 || rejectAmbiguousKeys(raw) != nil {
		return nil, errors.New("invalid OpenAPI document")
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, errors.New("invalid OpenAPI document")
	}
	version, _ := doc["openapi"].(string)
	if !strings.HasPrefix(version, "3.0.") && !strings.HasPrefix(version, "3.1.") {
		return nil, errors.New("OpenAPI 3.0 or 3.1 is required")
	}
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		return nil, errors.New("OpenAPI paths are required")
	}
	tools := make([]RESTTool, 0, len(c.Tools))
	for _, selected := range c.Tools {
		if selected.Name == "" || utf8.RuneCountInString(selected.Name) > 128 || selected.OperationID == "" || strings.TrimSpace(selected.Description) == "" {
			return nil, errors.New("tool name, description and operation_id are required")
		}
		if slices.ContainsFunc(tools, func(t RESTTool) bool { return t.Name == selected.Name }) {
			return nil, errors.New("duplicate tool name")
		}
		tool, err := compileRESTOperation(doc, paths, selected)
		if err != nil {
			return nil, fmt.Errorf("operation %q: %w", selected.OperationID, err)
		}
		tools = append(tools, tool)
	}
	return tools, nil
}

// resolveRESTObject は外部通信をせずに文書内の JSON Pointer をたどる。
func resolveRESTObject(doc map[string]any, value any, depth int, budget *int) (any, error) {
	*budget--
	if depth > 64 || *budget < 0 {
		return nil, errors.New("OpenAPI reference expansion exceeds the limit")
	}
	switch value := value.(type) {
	case map[string]any:
		if reference, exists := value["$ref"]; exists {
			ref, ok := reference.(string)
			if !ok || !strings.HasPrefix(ref, "#/") {
				return nil, errors.New("only document-local references are supported")
			}
			var target any = doc
			for key := range strings.SplitSeq(ref[2:], "/") {
				object, ok := target.(map[string]any)
				if !ok {
					return nil, errors.New("invalid OpenAPI reference")
				}
				target = object[strings.NewReplacer("~1", "/", "~0", "~").Replace(key)]
			}
			if target == nil {
				return nil, errors.New("unresolved OpenAPI reference")
			}
			return resolveRESTObject(doc, target, depth+1, budget)
		}
		out := make(map[string]any, len(value))
		for key, child := range value {
			resolved, err := resolveRESTObject(doc, child, depth+1, budget)
			if err != nil {
				return nil, err
			}
			out[key] = resolved
		}
		return out, nil
	case []any:
		out := make([]any, len(value))
		for i, child := range value {
			resolved, err := resolveRESTObject(doc, child, depth+1, budget)
			if err != nil {
				return nil, err
			}
			out[i] = resolved
		}
		return out, nil
	default:
		return value, nil
	}
}

func compileRESTOperation(doc, paths map[string]any, selected RESTSelection) (RESTTool, error) {
	var tool RESTTool
	var operation, item map[string]any
	for template, raw := range paths {
		budget := 20000
		resolved, err := resolveRESTObject(doc, raw, 0, &budget)
		if err != nil {
			return tool, err
		}
		candidate, _ := resolved.(map[string]any)
		for _, method := range []string{"get", "post", "put", "patch", "delete", "head", "options"} {
			op, _ := candidate[method].(map[string]any)
			if op["operationId"] != selected.OperationID {
				continue
			}
			if operation != nil {
				return tool, errors.New("duplicate operation_id")
			}
			operation, item = op, candidate
			tool = RESTTool{Name: selected.Name, Description: selected.Description, method: strings.ToUpper(method), template: template}
		}
	}
	if operation == nil || !validRESTTemplate(tool.template) {
		return tool, errors.New("operation or path is invalid")
	}
	properties := map[string]any{}
	required := []string{}
	pathParams := map[string]bool{}
	parameters := map[string]map[string]any{}
	for _, source := range []map[string]any{item, operation} {
		params, _ := source["parameters"].([]any)
		for _, raw := range params {
			p, _ := raw.(map[string]any)
			name, _ := p["name"].(string)
			location, _ := p["in"].(string)
			parameters[location+":"+name] = p
		}
	}
	for _, p := range parameters {
		name, _ := p["name"].(string)
		location, _ := p["in"].(string)
		schema, _ := p["schema"].(map[string]any)
		typ, _ := schema["type"].(string)
		array := typ == "array"
		if name == "" || properties[name] != nil || schema == nil || (location != "path" && location != "query") || p["style"] != nil || p["explode"] != nil || p["allowReserved"] == true {
			return tool, errors.New("unsupported or ambiguous parameter")
		}
		if array {
			items, _ := schema["items"].(map[string]any)
			typ, _ = items["type"].(string)
		}
		if !slices.Contains([]string{"string", "integer", "number", "boolean"}, typ) || (array && location == "path") {
			return tool, errors.New("unsupported parameter type")
		}
		if location == "path" && !strings.Contains(tool.template, "{"+name+"}") {
			return tool, errors.New("path parameter does not appear in the path")
		}
		if location == "path" {
			pathParams[name] = true
		}
		properties[name] = schema
		if p["required"] == true || location == "path" {
			required = append(required, name)
		}
		tool.parameters = append(tool.parameters, restParameter{name, location, array})
	}
	for segment := range strings.SplitSeq(tool.template, "/") {
		if name, ok := strings.CutPrefix(segment, "{"); ok && strings.HasSuffix(name, "}") && !pathParams[strings.TrimSuffix(name, "}")] {
			return tool, errors.New("path parameter is not declared")
		}
	}
	if raw, exists := operation["requestBody"]; exists {
		body, _ := raw.(map[string]any)
		content, _ := body["content"].(map[string]any)
		media, _ := content["application/json"].(map[string]any)
		schema, _ := media["schema"].(map[string]any)
		if schema == nil || properties["body"] != nil {
			return tool, errors.New("JSON body schema is required")
		}
		tool.hasBody = true
		properties["body"] = schema
		if body["required"] == true {
			required = append(required, "body")
		}
	}
	slices.Sort(required)
	tool.schema = map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
	encoded, err := json.Marshal(tool.schema)
	if err != nil {
		return tool, err
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(encoded, &schema); err != nil {
		return tool, err
	}
	tool.validator, err = schema.Resolve(nil)
	return tool, err
}

func validRESTTemplate(template string) bool {
	return strings.HasPrefix(template, "/") && !strings.ContainsAny(template, "?#%\\") && !strings.Contains(template, "//") && (path.Clean(template) == template || path.Clean(template)+"/" == template)
}

func (t RESTTool) Request(baseURL string, arguments map[string]json.RawMessage) (RESTRequest, error) {
	if arguments == nil {
		arguments = map[string]json.RawMessage{}
	}
	encoded, err := json.Marshal(arguments)
	if err != nil {
		return RESTRequest{}, err
	}
	var values map[string]any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	if err := decoder.Decode(&values); err != nil || t.validator.Validate(values) != nil {
		return RESTRequest{}, errors.New("invalid tool arguments")
	}
	base, err := url.Parse(baseURL)
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return RESTRequest{}, errors.New("invalid REST base URL")
	}
	target := t.template
	query := url.Values{}
	for _, p := range t.parameters {
		value, exists := values[p.name]
		if !exists {
			continue
		}
		switch {
		case p.location == "path":
			segment := fmt.Sprint(value)
			if segment == "" || segment == "." || segment == ".." || strings.ContainsAny(segment, "/\\%{}\x00\r\n\t") {
				return RESTRequest{}, errors.New("invalid path argument")
			}
			target = strings.ReplaceAll(target, "{"+p.name+"}", url.PathEscape(segment))
		case p.array:
			elements, ok := value.([]any)
			if !ok {
				return RESTRequest{}, errors.New("invalid query argument")
			}
			for _, element := range elements {
				query.Add(p.name, fmt.Sprint(element))
			}
		default:
			query.Add(p.name, fmt.Sprint(value))
		}
	}
	if strings.ContainsAny(target, "{}") {
		return RESTRequest{}, errors.New("unbound path parameter")
	}
	// 連結後のパスを URL として再解釈しない。引数が宛先を変えることを防ぐ。
	base.RawPath = strings.TrimRight(base.EscapedPath(), "/") + target
	base.Path, err = url.PathUnescape(base.RawPath)
	if err != nil || strings.Contains(base.Path, "//") || (path.Clean(base.Path) != base.Path && path.Clean(base.Path)+"/" != base.Path) {
		return RESTRequest{}, errors.New("invalid REST path")
	}
	base.RawQuery = query.Encode()
	request := RESTRequest{Method: t.method, URL: base.String(), Headers: http.Header{"Accept": {"application/json"}}}
	if t.hasBody && arguments["body"] != nil {
		request.Body = arguments["body"]
		request.Headers.Set("Content-Type", "application/json")
	}
	return request, nil
}
