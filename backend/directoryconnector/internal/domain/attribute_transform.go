package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
)

// AttributeTransform は検証済みの正規表現による属性値の置換である (REQ-DIRECTORYCONNECTOR-010)。
type AttributeTransform struct {
	pattern     *regexp.Regexp
	replacement string
}

// AttributeMapping は宛先属性ごとの取得元と検証済みの変換を保持する。
type AttributeMapping struct {
	Attributes Mapping
	Transforms AttributeTransforms
}

type AttributeTransforms map[string]*AttributeTransform

func (m AttributeMapping) transform(name, value string) string {
	if transform := m.Transforms[name]; transform != nil && value != "" {
		return transform.Apply(value)
	}
	return value
}

var replacementReference = regexp.MustCompile(`\$\$|\$\{([\pL\p{Nd}_]+)\}|\$([\pL\p{Nd}_]+)|\$`)

func NewAttributeTransform(pattern, replacement string) (*AttributeTransform, error) {
	if pattern == "" {
		return nil, errors.New("pattern is required")
	}
	compiled, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid pattern: %w", err)
	}
	// Go の置換は存在しないキャプチャを空文字列にするため、設定の誤りを読み取り時に検出する。
	for _, reference := range replacementReference.FindAllStringSubmatch(replacement, -1) {
		switch reference[0] {
		case "$$":
			continue
		case "$":
			return nil, errors.New("invalid replacement: use $$ for a literal dollar sign")
		}
		name := reference[1]
		if name == "" {
			name = reference[2]
		}
		if index, err := strconv.Atoi(name); err == nil && strconv.Itoa(index) == name {
			if index <= compiled.NumSubexp() {
				continue
			}
		} else if compiled.SubexpIndex(name) >= 0 {
			continue
		}
		return nil, fmt.Errorf("replacement references unknown capture %q", name)
	}
	return &AttributeTransform{pattern: compiled, replacement: replacement}, nil
}

// Apply は元の属性値の一致箇所をすべて置き換える。LDAP の読み取りには作用しない。
func (t *AttributeTransform) Apply(value string) string {
	return t.pattern.ReplaceAllString(value, t.replacement)
}
