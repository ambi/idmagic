package manifests_yaml

import (
	"fmt"

	seedingdomain "github.com/ambi/idmagic/backend/seeding/domain"
	"github.com/goccy/go-yaml"
)

// Encode はマニフェストを Load が読む YAML にする。同じマニフェストから同じバイト列を作る。
func Encode(manifest seedingdomain.Manifest) ([]byte, error) {
	if err := manifest.Validate(); err != nil {
		return nil, err
	}
	encoded, err := yaml.MarshalWithOptions(manifest, yaml.IndentSequence(true))
	if err != nil {
		return nil, fmt.Errorf("encode seed manifest: %w", err)
	}
	return encoded, nil
}
