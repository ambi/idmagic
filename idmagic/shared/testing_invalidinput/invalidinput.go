// Package testing_invalidinput は、公開契約の OpenAPI の宣言から、不正な値を送る要求を組み立てる。
// 本文は、宣言に沿った値を一つずつ壊して、手前の検証を通った先まで届かせる。
package testing_invalidinput

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
)

// SampleID は、宣言から組み立てた値が識別子の項目に入れる値である。検査する側は、この ID の実体を用意する。
const SampleID = "00000000-0000-4000-8000-000000000101"

// BrokenSegments は、経路の識別子を置き換える値である。
var BrokenSegments = []string{"not-a-uuid", "\x00", "\xff", "..", "a/b", strings.Repeat("a", 5_000)}

// badTexts は、文字列を受ける場所へ送る値である。
var badTexts = []string{
	"", " ", "\x00", "a\x00b", "\xff\xfe", strings.Repeat("a", 20_000), "not-a-uuid",
	"00000000-0000-0000-0000-000000000000", "-1", "999999999999999999999999", "1e309",
	"%", "%zz", "'\"<>&;{{}}", "../../../etc/passwd", "http://[::1", "a\r\nX-Injected: 1", "\u202e\U0001F600",
}

// badJSON は、宣言された型ごとの、JSON の一つの値を置き換える値である。型の違う値は、どの項目でも
// 同じ復号の拒否に当たるので、一つずつだけ混ぜる。
var badJSON = struct{ text, number, boolean, container []string }{
	text:      []string{`null`, `1`, `{}`},
	number:    []string{`null`, `"a"`, `0`, `-1`, `1.5`, `1e309`, `2147483648`, `9223372036854775807`, `9223372036854775808`},
	boolean:   []string{`null`, `false`, `"a"`},
	container: []string{`null`, `"a"`, `{}`, `[]`, `[null]`, `[{}]`, `{"":null}`, strings.Repeat("[", 10_000) + strings.Repeat("]", 10_000)},
}

// encodedName は、値を復号したり署名を検証したりしてから使う項目の名前である。
var encodedName = regexp.MustCompile(`(?i)token|assertion|saml|request|cursor|hint|code|state|proof|wresult|wctx|jwt|credential|client_data|secret`)

// textsFor は、文字列の項目へ送る値である。
func textsFor(name string) []string {
	if encodedName.MatchString(name) {
		return slices.Concat(badTexts, badEncodedTexts())
	}
	return badTexts
}

// badEncodedTexts は、復号してから使う項目へ送る、壊れた中身を包んだ値である。
func badEncodedTexts() []string {
	b64 := base64.RawURLEncoding.EncodeToString
	jwt := func(header, payload string) string { return b64([]byte(header)) + "." + b64([]byte(payload)) + ".c2ln" }
	deflated := func(s string) string {
		var buffer bytes.Buffer
		writer, _ := flate.NewWriter(&buffer, flate.BestSpeed)
		_, _ = writer.Write([]byte(s))
		_ = writer.Close()
		return base64.StdEncoding.EncodeToString(buffer.Bytes())
	}
	out := []string{
		"a.b.c", "a.b.c.d.e", jwt(`null`, `null`), jwt(`{"alg":"none"}`, `{}`),
		jwt(`{"alg":"RS256","kid":1,"crit":{}}`, `{"aud":{},"sub":1,"exp":1e309}`),
		jwt(`{"alg":"PS256","kid":"\u0000"}`, `{"iss":"\u0000","sub":"\u0000","jti":"\u0000"}`),
	}
	for _, content := range []string{
		"", "\x00\xff", "null", `{"\u0000":null}`, "a|\x00", "<a>", "<a xmlns:b=\"\x00\"/>",
		`<!DOCTYPE a [<!ENTITY e "e">]><a>&e;</a>`, strings.Repeat("<a>", 10_000),
	} {
		out = append(out, base64.StdEncoding.EncodeToString([]byte(content)), deflated(content))
	}
	return out
}

// badHeaders は、復号してから使うヘッダーの値である。
func badHeaders() []http.Header {
	b64 := base64.RawURLEncoding.EncodeToString
	jwt := func(header, payload string) string { return b64([]byte(header)) + "." + b64([]byte(payload)) + ".c2ln" }
	basic := func(s string) string { return "Basic " + base64.StdEncoding.EncodeToString([]byte(s)) }
	authorizations := []string{
		"Basic !!!", basic("no-colon"), basic("\x00:\x00"), basic("\xff:\xfe"), basic("%zz:%"), basic("%00:%ff"),
		basic("client:\x00"), basic(strings.Repeat("a", 10_000) + ":b"),
		"Bearer ", "Bearer a.b.c", "Bearer " + jwt(`{"alg":"none"}`, `{}`), "Bearer " + jwt(`null`, `null`),
		"Bearer " + jwt(`{"alg":"PS256","kid":"\u0000"}`, `{"sub":"\u0000","iss":1,"exp":"x"}`),
		"Bearer " + jwt(`{"alg":"RS256","kid":1,"crit":{}}`, `{"aud":{},"scope":[],"exp":1e309}`),
		"DPoP a.b.c",
	}
	headers := make([]http.Header, 0, len(authorizations)+6)
	for _, value := range authorizations {
		headers = append(headers, http.Header{"Authorization": {value}})
	}
	return append(headers,
		http.Header{"Dpop": {jwt(`{"typ":"dpop+jwt","alg":"ES256","jwk":{"kty":"EC","x":1}}`, `{"htu":1}`)}},
		http.Header{"Cookie": {"idmagic_session=%zz; idmagic_csrf=\"; __Host-idmagic_session=" + strings.Repeat("a", 5_000)}},
		http.Header{"X-Forwarded-For": {"not-an-ip, \x00, 999.999.999.999"}},
		http.Header{"If-Match": {"W/\"\x00"}, "Idempotency-Key": {"\"" + strings.Repeat("a", 5_000)}},
		http.Header{"Content-Type": {"application/json; charset=\x00"}},
		http.Header{"Accept-Language": {strings.Repeat("a;q=2,", 1_000)}},
	)
}

// Document は、OpenAPI の文書のうち、要求を組み立てるのに使う部分である。
type Document struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas    map[string]map[string]any `json:"schemas"`
		Parameters map[string]Parameter      `json:"parameters"`
	} `json:"components"`
	// Client は、フォームの不正な値をクライアント認証の先へ届かせる Authorization ヘッダーである。なければ送らない。
	Client http.Header `json:"-"`
}

// Parameter は、クエリなどの引数の宣言である。
type Parameter struct {
	Ref  string `json:"$ref"`
	Name string `json:"name"`
	In   string `json:"in"`
}

// Operation は、一つの操作の要求の宣言である。
type Operation struct {
	Parameters  []Parameter `json:"parameters"`
	RequestBody struct {
		Content map[string]Content `json:"content"`
	} `json:"requestBody"`
}

// Content は、一つの媒体型の本文の宣言である。
type Content struct {
	Schema map[string]any `json:"schema"`
}

// PlausibleText は、項目の名前から、形式の検証を通りそうな文字列を選ぶ。
func PlausibleText(name string) string {
	switch name = strings.ToLower(name); {
	case strings.Contains(name, "password"):
		return "sweep-password-1234"
	case strings.Contains(name, "email"):
		return "sweep@example.com"
	case strings.Contains(name, "uri"), strings.Contains(name, "url"), strings.Contains(name, "issuer"),
		strings.Contains(name, "endpoint"), strings.Contains(name, "audience"):
		return "https://sweep.example.com/x"
	case strings.Contains(name, "domain"):
		return "sweep.example.com"
	case strings.HasSuffix(name, "_at"):
		return "2030-01-01T00:00:00Z"
	case strings.HasSuffix(name, "_id"), name == "sub":
		return SampleID
	default:
		return "a"
	}
}

// Sample は、宣言に沿った値を一つ組み立てる。text は文字列の項目の値を、項目の名前から選ぶ。
func (d *Document) Sample(schema map[string]any, name string, text func(string) string, depth int) any {
	if depth > 6 {
		return nil
	}
	if ref, ok := schema["$ref"].(string); ok {
		return d.Sample(d.Components.Schemas[ref[strings.LastIndex(ref, "/")+1:]], name, text, depth+1)
	}
	if values, ok := schema["enum"].([]any); ok && len(values) > 0 {
		return values[0]
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		if choices, ok := schema[key].([]any); ok && len(choices) > 0 {
			choice, _ := choices[0].(map[string]any)
			return d.Sample(choice, name, text, depth+1)
		}
	}
	object := map[string]any{}
	if parts, ok := schema["allOf"].([]any); ok {
		for _, part := range parts {
			child, _ := part.(map[string]any)
			sampled := d.Sample(child, name, text, depth+1)
			if fields, ok := sampled.(map[string]any); ok {
				maps.Copy(object, fields)
			} else if len(parts) == 1 {
				return sampled
			}
		}
	}
	switch schema["type"] {
	case "string":
		return text(name)
	case "integer", "number":
		return 1
	case "boolean":
		return true
	case "array":
		items, _ := schema["items"].(map[string]any)
		return []any{d.Sample(items, name, text, depth+1)}
	}
	properties, _ := schema["properties"].(map[string]any)
	for field, property := range properties {
		child, _ := property.(map[string]any)
		object[field] = d.Sample(child, field, text, depth+1)
	}
	return object
}

// withEmptyArrays は、値の中の配列をすべて空にする。
func withEmptyArrays(value any) any {
	switch typed := value.(type) {
	case []any:
		return []any{}
	case map[string]any:
		out := make(map[string]any, len(typed))
		for name, child := range typed {
			out[name] = withEmptyArrays(child)
		}
		return out
	}
	return value
}

// Mutations は、値の中の一か所だけを壊した JSON の一覧を返す。
func Mutations(value any) []string {
	encode := func(text string) string {
		data, err := json.Marshal(text)
		if err != nil {
			return `""`
		}
		return string(data)
	}
	var out []string
	switch typed := value.(type) {
	case string:
		out = slices.Clone(badJSON.text)
		for _, text := range badTexts {
			out = append(out, encode(text))
		}
	case bool:
		return badJSON.boolean
	case int, float64:
		return badJSON.number
	case map[string]any:
		out = slices.Clone(badJSON.container)
		for name, child := range typed {
			for _, mutated := range Mutations(child) {
				copied := maps.Clone(typed)
				copied[name] = json.RawMessage(mutated)
				if data, err := json.Marshal(copied); err == nil {
					out = append(out, string(data))
				} else {
					// 上限を超える数値や深い入れ子は Marshal できないので、手で組み立てる。
					out = append(out, `{`+encode(name)+`:`+mutated+`}`)
				}
			}
		}
	case []any:
		out = slices.Clone(badJSON.container)
		if len(typed) > 0 {
			for _, mutated := range Mutations(typed[0]) {
				out = append(out, `[`+mutated+`]`)
			}
		}
	}
	return out
}

// Probe は、一つの操作へ送る要求のうち、メソッドと経路のほかの部分である。
type Probe struct {
	Query, ContentType, Body string
	Header                   http.Header
	// Intact は、壊していない本文である。存在しない識別子へも送り、検証の先の不在の扱いを確かめる。
	Intact bool
}

// CommonProbes は、probes の先頭にある、宣言によらずどの経路へも送る要求の数である。
const CommonProbes = 4

// Probes は一つの操作へ送る要求の一覧を組み立てる。
func (d *Document) Probes(method string, operation Operation) []Probe {
	const jsonType, formType = "application/json", "application/x-www-form-urlencoded"
	var queryNames []string
	for _, parameter := range operation.Parameters {
		if parameter.Ref != "" {
			parameter = d.Components.Parameters[parameter.Ref[strings.LastIndex(parameter.Ref, "/")+1:]]
		}
		if parameter.In == "query" {
			queryNames = append(queryNames, parameter.Name)
		}
	}
	// 何も宣言しない経路にも、本文、クエリ、ヘッダーの不正な値は届く。
	out := []Probe{{}, {Query: "a=%zz&%00=%ff"}, {ContentType: jsonType, Body: "{"}, {ContentType: formType, Body: "a=%zz&%ff=%00"}}
	for _, name := range queryNames {
		for _, text := range textsFor(name) {
			out = append(out, Probe{Query: url.Values{name: {text}}.Encode()})
		}
		out = append(out, Probe{Query: name + "=a&" + name + "=b"}, Probe{Query: name + "[]=1"})
	}
	for _, header := range badHeaders() {
		out = append(out, Probe{Header: header, ContentType: formType, Body: "grant_type=client_credentials"})
	}
	if method == http.MethodGet {
		return out
	}
	for mediaType, content := range operation.RequestBody.Content {
		switch {
		case strings.Contains(mediaType, "json"):
			// 最短の値は手前の拒否を、形式に合う値はその先の検証を通る。
			// 配列を空にした値は、配列の要素の拒否より後の検証を通る。
			plausible := d.Sample(content.Schema, "", PlausibleText, 0)
			bodies := slices.Concat(Mutations(plausible), Mutations(withEmptyArrays(plausible)))
			for _, whole := range []any{plausible, d.Sample(content.Schema, "", func(string) string { return "a" }, 0)} {
				if data, err := json.Marshal(whole); err == nil {
					out = append(out, Probe{ContentType: mediaType, Body: string(data), Intact: true})
				}
			}
			slices.Sort(bodies)
			for _, body := range slices.Compact(bodies) {
				out = append(out, Probe{ContentType: mediaType, Body: body})
			}
		case mediaType == formType:
			fields, _ := d.Sample(content.Schema, "", PlausibleText, 0).(map[string]any)
			base := url.Values{}
			for name := range fields {
				base.Set(name, PlausibleText(name))
			}
			for name := range fields {
				for _, text := range textsFor(name) {
					values := maps.Clone(base)
					values.Set(name, text)
					out = append(out, Probe{ContentType: formType, Body: values.Encode()})
					if d.Client != nil {
						out = append(out, Probe{Header: d.Client, ContentType: formType, Body: values.Encode()})
					}
				}
				out = append(out, Probe{ContentType: formType, Body: base.Encode() + "&" + url.QueryEscape(name) + "=b"})
			}
		default:
			// アップロードとプロトコルの本文は、宣言された媒体型で壊れた中身を送る。
			contentType := mediaType
			if mediaType == "multipart/form-data" {
				contentType += "; boundary=b"
			}
			part := "--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"../\x00.png\"\r\nContent-Type: image/png\r\n\r\n"
			for _, body := range []string{
				"", "\x00\xff\xfe", "a,b\n\"c", "a,a\n1,2,3\n", "\xef\xbb\xbfusername\n\x00\n", "<a><b></a>",
				`<?xml version="1.0"?><!DOCTYPE a [<!ENTITY e "e">]><a>&e;</a>`, "a.b.c", strings.Repeat("<a>", 10_000),
				part + "not-an-image\r\n--b--\r\n", part + "\x89PNG\r\n\x1a\n", "--b--\r\n",
			} {
				out = append(out, Probe{ContentType: contentType, Body: body})
			}
		}
	}
	return out
}

// Load は、生成した OpenAPI の文書を読む。
func Load(path string) (*Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	document := &Document{}
	return document, json.Unmarshal(data, document)
}

// Operations は、文書が宣言する操作を「メソッド パス」で引ける形で返す。
func (d *Document) Operations() map[string]Operation {
	out := map[string]Operation{}
	for path, methods := range d.Paths {
		for method, raw := range methods {
			var operation Operation
			if json.Unmarshal(raw, &operation) == nil {
				out[strings.ToUpper(method)+" "+path] = operation
			}
		}
	}
	return out
}
