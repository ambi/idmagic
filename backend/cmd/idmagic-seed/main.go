package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/ambi/idmagic/backend/cmd/internal/bootstrap"
	seedingdomain "github.com/ambi/idmagic/backend/seeding/domain"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// 環境由来の設定は flag 解析より先に読んで検証する。flag は環境値を上書きし、
	// 検証エラーは Assemble や seed 適用より前に集約して返す (REQ-SYSTEM-016)。
	loader := bootstrap.NewConfigLoader(os.Getenv)
	shared := bootstrap.LoadSharedConfig(loader)
	seed := bootstrap.LoadSeedConfig(loader)
	if err := loader.Err(); err != nil {
		return fmt.Errorf("load startup configuration: %w", err)
	}
	bootstrap.LogFeatureWarnings(context.Background(), shared.Features)

	if len(args) > 0 && args[0] == "export" {
		return runExport(shared, args[1:])
	}
	return runSeed(shared, seed, args)
}

func runSeed(shared bootstrap.SharedConfig, seed bootstrap.SeedConfig, args []string) error {
	flags := flag.NewFlagSet("idmagic-seed", flag.ContinueOnError)
	var environment, profile, mode, manifestPath, tenantRealm, redirectURIs, generatorSeed string
	var count, batchSize int
	var allowLarge bool
	flags.StringVar(&environment, "environment", seed.Environment, "seed environment (required)")
	flags.StringVar(&profile, "profile", seed.Profile, "seed profile (required)")
	flags.StringVar(&mode, "mode", "dry_run", "seed mode: dry_run or apply")
	flags.StringVar(&manifestPath, "manifest", seed.ManifestPath, "root seed manifest path (defaults to profile manifest)")
	flags.StringVar(&tenantRealm, "tenant", "", "target tenant realm (configuration profile only)")
	flags.StringVar(&redirectURIs, "first-party-redirect-uris", strings.Join(seed.FirstPartyRedirectURIs, ","), "comma-separated first-party redirect URIs")
	flags.StringVar(&generatorSeed, "generator-seed", seed.GeneratorSeed, "deterministic performance generator seed")
	flags.IntVar(&count, "count", 0, "performance profile record count")
	flags.IntVar(&batchSize, "batch-size", 0, "bounded apply batch size (default 250)")
	flags.BoolVar(&allowLarge, "allow-large", false, "allow performance count above the default safety limit")
	if err := flags.Parse(args); err != nil {
		return err
	}

	request := seedingdomain.Request{
		Environment: seedingdomain.Environment(environment), Profile: seedingdomain.Profile(profile), Mode: seedingdomain.Mode(mode),
		ManifestPath: manifestPath, TenantRealm: tenantRealm, GeneratorSeed: generatorSeed, Count: count, BatchSize: batchSize,
		AllowLarge: allowLarge, FirstPartyRedirectURIs: bootstrap.ParseSeedRedirectURIs(redirectURIs),
	}
	deps, err := bootstrap.Assemble(context.Background(), shared)
	if err == nil {
		defer deps.Close()
		var plan seedingdomain.Plan
		plan, err = bootstrap.Seed(context.Background(), deps, request, seed.SecretRoot)
		if err == nil {
			err = json.NewEncoder(os.Stdout).Encode(plan)
		}
	}
	return err
}

// runExport はテナントの構成マニフェストを出力先に書き、報告を標準エラーに書く (REQ-SEEDING-014)。
func runExport(shared bootstrap.SharedConfig, args []string) error {
	flags := flag.NewFlagSet("idmagic-seed export", flag.ContinueOnError)
	var tenantRealm, output string
	flags.StringVar(&tenantRealm, "tenant", "", "tenant realm to export (required)")
	flags.StringVar(&output, "output", "", "manifest output path (defaults to standard output)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(tenantRealm) == "" {
		return fmt.Errorf("export requires -tenant")
	}
	deps, err := bootstrap.Assemble(context.Background(), shared)
	if err != nil {
		return err
	}
	defer deps.Close()
	manifest, report, err := bootstrap.ExportConfiguration(context.Background(), deps, tenantRealm)
	if err != nil {
		return err
	}
	if err := writeManifest(output, manifest); err != nil {
		return err
	}
	return json.NewEncoder(os.Stderr).Encode(report)
}

func writeManifest(output string, manifest []byte) error {
	if output == "" {
		_, err := os.Stdout.Write(manifest)
		return err
	}
	file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("open export output: %w", err)
	}
	if _, err := file.Write(manifest); err != nil {
		_ = file.Close()
		return fmt.Errorf("write export output: %w", err)
	}
	return file.Close()
}
