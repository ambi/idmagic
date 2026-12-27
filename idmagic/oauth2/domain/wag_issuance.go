package domain

// WAGIssuanceClaim は、WAG から発行したトークンが発行の根拠を記録するクレームの名前である。
const WAGIssuanceClaim = "wag"

// WAGIssuance は WAG の交換でトークンを発行した根拠である。主体の種類はほかの Agent のトークンと
// 同じなので、WAG から発行したトークンかはこの値の有無で見分ける (REQ-OAUTH2-115)。失効の判定は、
// 発行元の現在の状態と設定バージョンをこの値と照らす (REQ-OAUTH2-114)。
type WAGIssuance struct {
	ProviderID string
	// AgentLinkID は対応先の Agent を決めた対応付けである。
	AgentLinkID string
	// ProviderRevision は発行時の発行元の設定バージョンである。発行元か対応付けが変わればトークンを失効として扱う。
	ProviderRevision int64
}

// Valid は発行元、対応付けと設定バージョンがそろっているかを返す。
func (w WAGIssuance) Valid() bool {
	return w.ProviderID != "" && w.AgentLinkID != "" && w.ProviderRevision >= 1
}

// Claim はトークンへ書く形を返す。
func (w WAGIssuance) Claim() map[string]any {
	return map[string]any{"provider": w.ProviderID, "agent_link": w.AgentLinkID, "revision": w.ProviderRevision}
}

// ParseWAGIssuance は検証済みのペイロードから発行の根拠を読む。クレームがなければ nil を返す。
// クレームがあって形が正しくなければ空の値を返し、ほかのグラントのトークンとして扱わせない。
func ParseWAGIssuance(payload map[string]any) *WAGIssuance {
	value, found := payload[WAGIssuanceClaim]
	if !found {
		return nil
	}
	claim, _ := value.(map[string]any)
	provider, _ := claim["provider"].(string)
	link, _ := claim["agent_link"].(string)
	revision, _ := claim["revision"].(float64)
	issuance := WAGIssuance{ProviderID: provider, AgentLinkID: link, ProviderRevision: int64(revision)}
	if !issuance.Valid() || revision != float64(issuance.ProviderRevision) {
		return &WAGIssuance{}
	}
	return &issuance
}
