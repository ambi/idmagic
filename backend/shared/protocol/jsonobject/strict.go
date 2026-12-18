// Package jsonobject は、意味が一つに定まる JSON オブジェクトの読み取りとダイジェストを、作用のない計算として持つ。
// 承認した引数の照合と、MCP Gateway の規則が読む引数が同じ規則で値を読むために共有する。
package jsonobject

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strings"
)

// maxSafeInteger is the largest magnitude a float64 holds without merging neighbours.
const maxSafeInteger = 1 << 53

// maxSafeSignificantDigits is the precision every float64 round-trips in decimal.
const maxSafeSignificantDigits = 15

// ErrInvalid means the input has no single meaning to compare.
var ErrInvalid = errors.New("not a comparable JSON object")

// DecodeStrict reads a JSON object. An empty input is an empty object. Duplicate keys and numbers
// a float64 would round are refused: decoded numbers are float64, so a rounded number could
// match a value a human never saw.
func DecodeStrict(raw string) (map[string]any, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}, nil
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	value, err := decodeValue(decoder)
	if err != nil {
		return nil, ErrInvalid
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, ErrInvalid
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, ErrInvalid
	}
	return fields, nil
}

// Digest digests decoded fields. encoding/json orders map keys, which makes the encoding
// independent of the key order and whitespace of the input.
func Digest(fields map[string]any) (string, error) {
	if fields == nil {
		fields = map[string]any{}
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func decodeValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch typed := token.(type) {
	case json.Delim:
		if typed == '[' {
			return decodeArray(decoder)
		}
		return decodeObject(decoder)
	case json.Number:
		number, err := typed.Float64()
		if err != nil || math.Abs(number) >= maxSafeInteger || significantDigits(typed.String()) > maxSafeSignificantDigits {
			return nil, ErrInvalid
		}
		return number, nil
	default:
		return typed, nil
	}
}

// significantDigits counts the mantissa digits of a JSON number, ignoring leading zeros.
func significantDigits(number string) int {
	mantissa, _, _ := strings.Cut(strings.ToLower(number), "e")
	mantissa = strings.TrimLeft(strings.NewReplacer("-", "", ".", "").Replace(mantissa), "0")
	return len(mantissa)
}

func decodeArray(decoder *json.Decoder) (any, error) {
	out := []any{}
	for decoder.More() {
		value, err := decodeValue(decoder)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	_, err := decoder.Token()
	return out, err
}

func decodeObject(decoder *json.Decoder) (any, error) {
	out := map[string]any{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, _ := token.(string)
		if _, duplicate := out[key]; duplicate {
			return nil, ErrInvalid
		}
		value, err := decodeValue(decoder)
		if err != nil {
			return nil, err
		}
		out[key] = value
	}
	_, err := decoder.Token()
	return out, err
}
