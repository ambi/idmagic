package domain

// WAGIssuanceClaim は外部ワークロードのトークンが発行の根拠を記録するクレームの名前である。
const WAGIssuanceClaim = "wag"

// WAGIssuance は WAG の交換でトークンを発行した根拠である。評価は発行ポリシーを操作割当の主体にし、
// 失効の判定は発行元の現在の状態と設定バージョンをこの値と照らす (REQ-OAUTH2-110、REQ-OAUTH2-114)。
type WAGIssuance struct {
	ProviderID string
	PolicyID   string
	// ProviderRevision は発行時の発行元の設定バージョンである。設定が変わればトークンを失効として扱う。
	ProviderRevision int64
}

// Valid は発行元、発行ポリシーと設定バージョンがそろっているかを返す。
func (w WAGIssuance) Valid() bool {
	return w.ProviderID != "" && w.PolicyID != "" && w.ProviderRevision >= 1
}

// Claim はトークンへ書く形を返す。
func (w WAGIssuance) Claim() map[string]any {
	return map[string]any{"provider": w.ProviderID, "policy": w.PolicyID, "revision": w.ProviderRevision}
}

// ParseWAGIssuance は検証済みのペイロードのクレームを読む。欠けた値があれば ok を偽にする。
func ParseWAGIssuance(value any) (WAGIssuance, bool) {
	claim, _ := value.(map[string]any)
	provider, _ := claim["provider"].(string)
	policy, _ := claim["policy"].(string)
	revision, _ := claim["revision"].(float64)
	issuance := WAGIssuance{ProviderID: provider, PolicyID: policy, ProviderRevision: int64(revision)}
	if !issuance.Valid() || revision != float64(issuance.ProviderRevision) {
		return WAGIssuance{}, false
	}
	return issuance, true
}

// PrincipalTypeWAGPolicy は組み込みの操作割当で WAG の発行ポリシーを表す主体の型である。
const PrincipalTypeWAGPolicy = "wag_policy"

// PolicySubjectID は操作割当で発行ポリシーを名指す主体の ID である。発行元の ID で区切るので、
// 別の発行元のポリシーと衝突しない。
func (w WAGIssuance) PolicySubjectID() string {
	return w.ProviderID + "/" + w.PolicyID
}
