package ports

import (
	"context"
	"time"
)

// ReviewState は、リスクのあるサインインに対する管理者の確認の状態である。
type ReviewState string

const (
	Unreviewed           ReviewState = "unreviewed"
	ConfirmedSafe        ReviewState = "confirmed_safe"
	ConfirmedCompromised ReviewState = "confirmed_compromised"
)

// RiskySignIn は、水準が none でない一次認証の一回の成功の記録である。
type RiskySignIn struct {
	ID       string
	TenantID string
	UserID   string
	// SessionID は侵害の確認で終わらせるログインセッション。Cookie の値なので、API では返さない。
	SessionID   string
	DetectedAt  time.Time
	RiskLevel   string
	RiskSignals []string
	IP          string
	UserAgent   string
	// DeviceHash と NetworkHash は見慣れた性質の ValueHash と同じ計算の値。得られなければ空である。
	DeviceHash  string
	NetworkHash string
	State       ReviewState
	// 確認していなければ ReviewedByUserID は空、ReviewedAt は nil である。
	ReviewedByUserID string
	ReviewedAt       *time.Time
}

// Properties は、このサインインの端末とネットワークを見慣れた性質の形で返す。得られなかった値は含めない。
func (r RiskySignIn) Properties() []FamiliarProperty {
	return Properties(r.DeviceHash, r.NetworkHash)
}

// Properties は、空でないハッシュを見慣れた性質にする。
func Properties(deviceHash, networkHash string) []FamiliarProperty {
	properties := make([]FamiliarProperty, 0, 2)
	if deviceHash != "" {
		properties = append(properties, FamiliarProperty{Kind: PropertyDevice, ValueHash: deviceHash})
	}
	if networkHash != "" {
		properties = append(properties, FamiliarProperty{Kind: PropertyNetwork, ValueHash: networkHash})
	}
	return properties
}

// RiskySignInFilter は一覧の範囲である。State が空なら状態で絞り込まない。
type RiskySignInFilter struct {
	TenantID string
	State    ReviewState
}

// RiskySignInPosition は一覧の中の一件の位置である。
type RiskySignInPosition struct {
	DetectedAt time.Time
	ID         string
}

// Review は一件の記録に対する確認である。
type Review struct {
	TenantID   string
	ID         string
	State      ReviewState
	ReviewerID string
	At         time.Time
	// PropertyLimit は、安全の確認で種類ごとに残す見慣れた性質の件数である。
	PropertyLimit int
}

// RiskySignInRepository はリスクのあるサインインの記録である。
type RiskySignInRepository interface {
	Record(ctx context.Context, signIn RiskySignIn) error
	// Find はテナントの記録を返す。なければ nil を返す。
	Find(ctx context.Context, tenantID, id string) (*RiskySignIn, error)
	// ListPage は after より後ろの記録を、時刻と ID の降順で limit 件まで返す。nil なら先頭から返す。
	ListPage(ctx context.Context, filter RiskySignInFilter, after *RiskySignInPosition, limit int) ([]RiskySignIn, error)
	// ListPageBefore は before の直前の limit 件を、同じ降順で返す。nil なら末尾の limit 件を返す。
	ListPageBefore(ctx context.Context, filter RiskySignInFilter, before *RiskySignInPosition, limit int) ([]RiskySignIn, error)
	Count(ctx context.Context, filter RiskySignInFilter) (int64, error)
	// Review は確認の状態と見慣れた性質を一緒に確定する。ConfirmedSafe は記録の性質を At に使われた
	// ものとして記録し、ConfirmedCompromised は消す。既に同じ状態なら何も変えずに changed を false に
	// する。記録がなければ nil を返す。
	Review(ctx context.Context, review Review) (signIn *RiskySignIn, changed bool, err error)
	// DeleteAllForSub は User の記録をすべて消す。User の完全削除が呼ぶ。
	DeleteAllForSub(ctx context.Context, userID string) error
	// DeleteDetectedBefore は cutoff より前のサインインの記録を消す。保持期間の掃除が呼ぶ。
	DeleteDetectedBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

// Repository はサインインのリスクの保存先である。確認が両方の記録を一緒に変えるので、一つにまとめる。
type Repository interface {
	FamiliarPropertyRepository
	RiskySignInRepository
}
