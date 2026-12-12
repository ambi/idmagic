package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/goccy/go-yaml"
)

type cronJobManifest struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec struct {
		JobTemplate struct {
			Spec struct {
				Template struct {
					Spec struct {
						Containers []struct {
							Command []string `yaml:"command"`
							Args    []string `yaml:"args"`
						} `yaml:"containers"`
					} `yaml:"spec"`
				} `yaml:"template"`
			} `yaml:"spec"`
		} `yaml:"jobTemplate"`
	} `yaml:"spec"`
}

// 定期実行のマニフェストの引数がバッチの引数の解析で拒まれると、CronJob は起動のたびに失敗し続ける。
// ここでは各 CronJob の command を run へ渡し、引数が受け付けられて依存の組み立てまで進むことを確かめる。
// 組み立てた後の処理は、バッチごとのテストが確かめる。
func TestBatchCronJobArgumentsAreAccepted(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "infra", "k8s", "base", "batch-cronjobs.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	seen := map[string]bool{}
	for {
		var manifest cronJobManifest
		err := decoder.Decode(&manifest)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if manifest.Kind != "CronJob" {
			continue
		}
		containers := manifest.Spec.JobTemplate.Spec.Template.Spec.Containers
		if len(containers) != 1 {
			t.Fatalf("%s: containers = %d, want 1", manifest.Metadata.Name, len(containers))
		}
		command := append(append([]string{}, containers[0].Command...), containers[0].Args...)
		if len(command) < 2 || command[0] != "/app/idmagic-batch" {
			t.Fatalf("%s: command = %v, want /app/idmagic-batch with a batch name", manifest.Metadata.Name, command)
		}
		seen[command[1]] = true
		in, assembled := countedLaunch(nil)
		if err := run(t.Context(), command[1:], in); !errors.Is(err, errAssembled) {
			t.Errorf("%s: run(%v) = %v, want the arguments accepted and dependencies assembled", manifest.Metadata.Name, command[1:], err)
		}
		if *assembled != 1 {
			t.Errorf("%s: dependencies assembled %d times, want 1", manifest.Metadata.Name, *assembled)
		}
	}
	for _, batch := range []string{"retention-sweep", "signing-key-lifecycle", "data-key-lifecycle"} {
		if !seen[batch] {
			t.Errorf("no CronJob runs %s", batch)
		}
	}
}
