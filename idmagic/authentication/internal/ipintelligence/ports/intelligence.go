// Package ports は、IP から国、ASN、位置、匿名性を引く契約を持つ。
package ports

import (
	"context"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
)

// Intelligence は、運用者が置いたデータから IP の情報を引く。
type Intelligence interface {
	// Lookup は IP の情報を返す。データにない値と検索に失敗した値はゼロ値にし、失敗はログに残す。
	// 外部のデータの不具合でサインインを止めないため、エラーを返さない (REQ-AUTHENTICATION-055)。
	Lookup(ctx context.Context, ip string) authdomain.IPIntelligence
	// Sources は、使っているデータの提供元を名前の順に重複なく返す。
	Sources() []Source
}

// Source は、帰属を表示するデータの提供元である。
type Source struct {
	Name string
	URL  string
}

// Lookup は、データを設定しない構成 (intelligence が nil) ではゼロ値を返す。
func Lookup(ctx context.Context, intelligence Intelligence, ip string) authdomain.IPIntelligence {
	if intelligence == nil {
		return authdomain.IPIntelligence{}
	}
	return intelligence.Lookup(ctx, ip)
}
