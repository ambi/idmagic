package domain

// WorkloadSubjectClaim は、トークンの主体を得たワークロードを示すクレームの名前である (REQ-OAUTH2-148)。
const WorkloadSubjectClaim = "workload"

// WorkloadSubject は、外部の発行者が識別し、WorkloadIdentity が検証したワークロードである。
// Issuer は一致を確かめた場合だけ持つ。
type WorkloadSubject struct {
	Issuer  string `json:"iss,omitempty"`
	Subject string `json:"sub"`
}

// ParseWorkloadSubject は検証済みのペイロードからワークロードを読む。クレームがないか、`sub` が
// なければ nil を返す。
func ParseWorkloadSubject(payload map[string]any) *WorkloadSubject {
	claim, _ := payload[WorkloadSubjectClaim].(map[string]any)
	subject, _ := claim["sub"].(string)
	if subject == "" {
		return nil
	}
	issuer, _ := claim["iss"].(string)
	return &WorkloadSubject{Issuer: issuer, Subject: subject}
}
