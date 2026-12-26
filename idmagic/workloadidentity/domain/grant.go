package domain

import "time"

// WorkloadIdentityGrant は検証を通過した外部 attestation を写した idmagic principal。
// OAuth2 の token-exchange usecase はこれを subject として扱い、ClientID が
// 指す束縛済み OAuth2Client を自身の repository で解決して scope / grant_types の
// ダウンスコープ上限を得る (WorkloadIdentity は OAuth2Client の詳細を持たない)。
type WorkloadIdentityGrant struct {
	AgentID       string
	ClientID      string
	TrustBundleID string
	BindingID     string
}

// WorkloadClientAuthentication は、クライアントアサーションとして提示されたワークロードの
// トークンの検証を通過し、要求のクライアントが対応先の Agent に束縛されていることを確かめた結果
// (REQ-WORKLOADIDENTITY-017、REQ-WORKLOADIDENTITY-019)。OAuth2 はこれで `spiffe_jwt` と
// `federated_jwt` のクライアントを認証する。`spiffe_jwt` では、JTI があれば有効期限まで再利用を拒否する。
type WorkloadClientAuthentication struct {
	AgentID       string
	ClientID      string
	TrustBundleID string
	BindingID     string
	// Subject は検証したトークンの `sub` である。`spiffe_jwt` では SPIFFE ID である。
	Subject string
	// JTI はトークンの `jti` で、なければ空である。
	JTI       string
	ExpiresAt time.Time
}
