package domain

// VerifiedWorkloadSubject は、署名を検証できたワークロードのトークンの主体と、その主体を定めた
// 発行者の組である。Issuer は、信頼設定に登録した発行者と一致した場合だけ持つ。発行者を登録して
// いない spiffe の信頼設定は `iss` を確かめないので、トークンに `iss` があっても空にする。
type VerifiedWorkloadSubject struct {
	Subject string
	Issuer  string
}

// VerifiedSubject は、この信頼設定の鍵で署名を検証できたトークンのクレームから、検証した主体を
// 返す。claims が nil か `sub` がなければ空の値を返す。
func (b WorkloadTrustBundle) VerifiedSubject(claims *WorkloadSVIDClaims) VerifiedWorkloadSubject {
	if claims == nil || claims.Subject == "" {
		return VerifiedWorkloadSubject{}
	}
	verified := VerifiedWorkloadSubject{Subject: claims.Subject}
	if claims.Issuer == b.Issuer {
		verified.Issuer = b.Issuer
	}
	return verified
}
