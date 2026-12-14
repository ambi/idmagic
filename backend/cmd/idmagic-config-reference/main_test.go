package main

import (
	"path/filepath"
	"testing"
)

func TestValidateDoesNotReadOrWriteReference(t *testing.T) {
	t.Parallel()
	output := filepath.Join(t.TempDir(), "missing", "configuration.md")
	if err := run([]string{"--validate", "--output", output}); err != nil {
		t.Fatalf("validate declarations: %v", err)
	}
}
