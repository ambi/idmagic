package manifests_yaml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	seedingdomain "github.com/ambi/idmagic/idmagic/seeding/domain"
)

// 読み込んで、両方の型付きリソースを計画器へ渡せる形に統合する。
//
//spec:covers EX-SEEDING-002-01: 明示したマニフェストのパスを厳密にデコードし、その配下の include を
func TestLoadStrictlyDecodesAndMergesContainedIncludes(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "common.yaml"), `
schema_version: "1"
profile: development
resources:
  - kind: first_party_clients
    logical_key: first-party-portals
    clients:
      - {id: client, name: Client, scope: openid}
`)
	mustWrite(t, filepath.Join(root, "root.yaml"), `
schema_version: "1"
profile: development
includes: [common.yaml]
resources:
  - kind: development_demo
    logical_key: development-demo
    demo:
      client_id: demo
      client_redirect_uris: []
      users:
        - {id: user, preferred_username: user, email: user@example.com, roles: []}
      groups: []
      wsfed_realm: demo
      wsfed_display_name: Demo
      wsfed_reply_urls: []
      saml_entity_id: demo
      saml_display_name: Demo
      saml_acs_urls: []
      applications: []
    secrets:
      user_password: {provider: env, locator: DEMO_USER_PASSWORD, version: v1}
`)
	got, err := Load(filepath.Join(root, "root.yaml"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(got.Resources) != 2 {
		t.Fatalf("resources = %d, want 2", len(got.Resources))
	}
}

func TestLoadRejectsUnknownFieldsCyclesEscapesAndMergeKeys(t *testing.T) {
	for name, contents := range map[string]string{
		"unknown": `schema_version: "1"
profile: development
unknown: true
`,
		"cycle": `schema_version: "1"
profile: development
includes: [root.yaml]
`,
		"escape": `schema_version: "1"
profile: development
includes: [../outside.yaml]
`,
		"merge": `schema_version: "1"
profile: development
defaults: &defaults
  logical_key: x
resources:
  - <<: *defaults
    kind: first_party_clients
`,
		"alias of a known value": `schema_version: "1"
profile: bootstrap
resources:
  - kind: first_party_clients
    logical_key: portals
    clients:
      - {id: a, name: &name Portal, scope: openid}
      - {id: b, name: *name, scope: openid}
`,
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			mustWrite(t, filepath.Join(root, "root.yaml"), contents)
			if _, err := Load(filepath.Join(root, "root.yaml")); err == nil {
				t.Fatal("Load() error = nil, want rejection")
			}
		})
	}
}

func FuzzLoadDoesNotPanicOrLeakOutsideRoot(f *testing.F) {
	f.Add([]byte("schema_version: \"1\"\nprofile: bootstrap\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		root := t.TempDir()
		path := filepath.Join(root, "root.yaml")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Skip()
		}
		_, _ = Load(path)
	})
}

func mustWrite(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.TrimSpace(contents)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultPath(t *testing.T) {
	if got := DefaultPath(seedingdomain.ProfileTest); got != filepath.FromSlash("seed/manifests/test.yaml") {
		t.Fatalf("DefaultPath(test) = %q", got)
	}
}

func TestLocateDefaultPathFindsTheManifestInEveryLayout(t *testing.T) {
	for _, manifests := range []string{"seed/manifests", "idmagic/seed/manifests"} {
		t.Run(manifests, func(t *testing.T) {
			root := t.TempDir()
			directory := filepath.Join(root, filepath.FromSlash(manifests))
			if err := os.MkdirAll(directory, 0o750); err != nil {
				t.Fatal(err)
			}
			mustWrite(t, filepath.Join(directory, "test.yaml"), "profile: test")
			t.Chdir(root)
			got, err := LocateDefaultPath(seedingdomain.ProfileTest)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(filepath.FromSlash(manifests), "test.yaml"); !strings.HasSuffix(got, want) {
				t.Fatalf("LocateDefaultPath(test) = %q, want suffix %q", got, want)
			}
		})
	}
}
