package manifests_yaml

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	seedingdomain "github.com/ambi/idmagic/idmagic/seeding/domain"
	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

const (
	maxManifestBytes = 1 << 20
	maxIncludeDepth  = 16
	maxManifestFiles = 64
)

func DefaultPath(profile seedingdomain.Profile) string {
	return filepath.FromSlash(filepath.Join("seed", "manifests", string(profile)+".yaml"))
}

// LocateDefaultPath は、コンテナイメージの作業ディレクトリ、CLI の repository root、Go test の
// package working directory のどこからでも既定 manifest を見つける。
func LocateDefaultPath(profile seedingdomain.Profile) (string, error) {
	relative := DefaultPath(profile)
	current, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		for _, candidate := range []string{
			filepath.Join(current, relative),
			filepath.Join(current, "idmagic", relative),
		} {
			if info, statErr := os.Stat(candidate); statErr == nil && info.Mode().IsRegular() {
				return candidate, nil
			}
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("default seed manifest %q not found", relative)
		}
		current = parent
	}
}

func Load(path string) (seedingdomain.Manifest, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return seedingdomain.Manifest{}, fmt.Errorf("resolve seed manifest path: %w", err)
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return seedingdomain.Manifest{}, fmt.Errorf("resolve seed manifest root: %w", err)
	}
	state := loadState{root: root, active: map[string]bool{}, loaded: map[string]bool{}}
	manifest, err := state.load(absolute, 0)
	if err != nil {
		return seedingdomain.Manifest{}, err
	}
	manifest.Includes = nil
	if err := manifest.Validate(); err != nil {
		return seedingdomain.Manifest{}, err
	}
	return manifest, nil
}

type loadState struct {
	root   string
	active map[string]bool
	loaded map[string]bool
	count  int
}

func (s *loadState) load(path string, depth int) (seedingdomain.Manifest, error) {
	if depth > maxIncludeDepth {
		return seedingdomain.Manifest{}, fmt.Errorf("seed manifest include depth exceeds %d", maxIncludeDepth)
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return seedingdomain.Manifest{}, fmt.Errorf("resolve seed manifest: %w", err)
	}
	if !contained(s.root, canonical) {
		return seedingdomain.Manifest{}, fmt.Errorf("seed manifest include escapes root")
	}
	if s.active[canonical] {
		return seedingdomain.Manifest{}, fmt.Errorf("seed manifest include cycle")
	}
	if s.loaded[canonical] {
		return seedingdomain.Manifest{}, nil
	}
	s.count++
	if s.count > maxManifestFiles {
		return seedingdomain.Manifest{}, fmt.Errorf("seed manifest file count exceeds %d", maxManifestFiles)
	}
	data, err := readBounded(canonical, maxManifestBytes)
	if err != nil {
		return seedingdomain.Manifest{}, err
	}
	if hasUnsupportedYAMLFeature(data) {
		return seedingdomain.Manifest{}, fmt.Errorf("seed manifest anchors, aliases, and merge keys are not supported")
	}
	var current seedingdomain.Manifest
	decoder := yaml.NewDecoder(bytes.NewReader(data), yaml.Strict())
	if err := decoder.Decode(&current); err != nil {
		return seedingdomain.Manifest{}, fmt.Errorf("decode seed manifest: %w", err)
	}
	s.active[canonical] = true
	defer delete(s.active, canonical)
	merged := seedingdomain.Manifest{SchemaVersion: current.SchemaVersion, Profile: current.Profile, Source: current.Source}
	for _, include := range current.Includes {
		if filepath.IsAbs(include) || strings.Contains(include, "://") {
			return seedingdomain.Manifest{}, fmt.Errorf("seed manifest include must be a local relative path")
		}
		child, err := s.load(filepath.Join(filepath.Dir(canonical), filepath.Clean(include)), depth+1)
		if err != nil {
			return seedingdomain.Manifest{}, err
		}
		if child.SchemaVersion != "" && (child.SchemaVersion != current.SchemaVersion || child.Profile != current.Profile) {
			return seedingdomain.Manifest{}, fmt.Errorf("included seed manifest schema/profile mismatch")
		}
		if child.Source != nil {
			return seedingdomain.Manifest{}, fmt.Errorf("included seed manifest must not declare a source")
		}
		merged.Resources = append(merged.Resources, child.Resources...)
		merged.Generators = append(merged.Generators, child.Generators...)
	}
	merged.Resources = append(merged.Resources, current.Resources...)
	merged.Generators = append(merged.Generators, current.Generators...)
	s.loaded[canonical] = true
	return merged, nil
}

func contained(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func readBounded(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open seed manifest: %w", err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read seed manifest: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("seed manifest exceeds size limit")
	}
	return data, nil
}

// hasUnsupportedYAMLFeature は構文木からアンカー、エイリアス、マージキーを探す。
// 行の文字列から探すと、引用した値の " & " や " * " も拒否するため。解析できない入力は Decode が拒否する。
func hasUnsupportedYAMLFeature(data []byte) bool {
	file, err := parser.ParseBytes(data, 0)
	if err != nil {
		return false
	}
	finder := &unsupportedNodeFinder{}
	for _, document := range file.Docs {
		if document.Body != nil {
			ast.Walk(finder, document.Body)
		}
	}
	return finder.found
}

type unsupportedNodeFinder struct{ found bool }

func (f *unsupportedNodeFinder) Visit(node ast.Node) ast.Visitor {
	switch node.(type) {
	case *ast.AnchorNode, *ast.AliasNode, *ast.MergeKeyNode:
		f.found = true
		return nil
	}
	return f
}
