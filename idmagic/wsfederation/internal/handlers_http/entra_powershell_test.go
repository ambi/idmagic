package handlers_http

import (
	"strings"
	"testing"
	"unicode/utf8"
)

//spec:covers REQ-WSFEDERATION-007: 適用スクリプトは接続先の確認、バックアップ、差分の表示と承認を更新より前に置き、確認スクリプトは読み取りだけを行う。
func TestEntraGuidedScripts(t *testing.T) {
	scripts := entraGuidedScripts("contoso.example", "", map[string]string{"IssuerUri": "urn:contoso"})
	remaining := scripts.Apply
	for _, fragment := range []string{
		"$ErrorActionPreference = 'Stop'",
		"Connect-MgGraph",
		"if (-not $target.IsVerified)",
		"Get-MgContext).TenantId",
		"-before-",
		"$expected.Keys",
		"Read-Host",
		"Update-MgDomainFederationConfiguration",
		"-observation.json",
	} {
		_, after, found := strings.Cut(remaining, fragment)
		if !found {
			t.Fatalf("script lacks ordered step %q", fragment)
		}
		remaining = after
	}
	// ドメイン名は大文字と小文字を区別しないため、承認の入力は大文字と小文字を区別せずに比べる。
	if !strings.Contains(scripts.Apply, "to apply these changes')) -ne 'contoso.example'") {
		t.Fatal("approval must compare the typed domain name case-insensitively")
	}
	for _, fragment := range []string{"ReadWrite.All", "New-MgDomainFederationConfiguration", "Update-MgDomainFederationConfiguration"} {
		if strings.Contains(scripts.Verify, fragment) {
			t.Fatalf("verification script can write: %q", fragment)
		}
	}
	if !strings.Contains(scripts.Verify, graphReadOnlyScopes) || !strings.Contains(scripts.Verify, "-observation.json") {
		t.Fatal("verification must read with the dedicated scope and write the observation")
	}
}

//spec:covers REQ-WSFEDERATION-001: コマンドの値を PowerShell のリテラルとして保存し、引用符、変数、改行を実行されるコードにしないこと。
func TestEntraPowerShellCommandsPreserveLiteralValues(t *testing.T) {
	value := "urn:O'Brien:‘left’‚base‛:$env:HOME;$(throw 'bad')`\nnext"
	settings := map[string]string{"IssuerUri": value, "SigningCertificate": "base64=="}
	commands := entraPowerShellCommands("o'brien.example", settings)
	for _, command := range []string{commands.Create, commands.Update} {
		for _, want := range []string{
			"-DomainId 'o''brien.example'",
			"-IssuerUri 'urn:O''Brien:‘‘left’’‚‚base‛‛:$env:HOME;$(throw ''bad'')`\nnext'",
			"-SigningCertificate 'base64=='",
		} {
			if !strings.Contains(command, want) {
				t.Fatalf("command lacks literal %q: %s", want, command)
			}
		}
	}
	if commands != entraPowerShellCommands("o'brien.example", settings) {
		t.Fatal("commands must be deterministic")
	}
}

//spec:covers REQ-WSFEDERATION-001: 一つの単一引用符リテラルから脱出せず、元の文字列を PowerShell に渡すこと。
func FuzzPowerShellLiteral(f *testing.F) {
	for _, value := range []string{"", "contoso.com", "O'Brien", "‘’‚‛'", "';throw 'oops'", "$env:HOME;$(throw 1)`\n日本語\r\n\""} {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, value string) {
		if !utf8.ValidString(value) {
			t.Skip("HTTP JSON が返す文字列は UTF-8 である")
		}
		literal := []rune(powerShellLiteral(value))
		if len(literal) < 2 || literal[0] != '\'' || literal[len(literal)-1] != '\'' {
			t.Fatalf("not a single-quoted literal: %q", string(literal))
		}
		var decoded strings.Builder
		// PowerShell の引用符の走査に従い、内側の引用符は必ず二文字を消費する。
		for i := 1; i < len(literal)-1; i++ {
			ch := literal[i]
			if ch == '\'' || ch >= '\u2018' && ch <= '\u201b' {
				if i+1 >= len(literal)-1 || literal[i+1] != ch {
					t.Fatalf("literal escapes into code: %q", string(literal))
				}
				i++
			}
			decoded.WriteRune(ch)
		}
		if decoded.String() != value {
			t.Fatalf("decoded %q, want %q", decoded.String(), value)
		}
	})
}
