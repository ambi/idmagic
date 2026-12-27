package ports

import (
	"context"
	"time"

	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

type WAGRepository interface {
	Settings(context.Context, string) (workloaddomain.WAGSettings, error)
	SetEnabled(context.Context, string, bool) (workloaddomain.WAGSettings, error)
	List(context.Context, string) ([]workloaddomain.WAGProvider, error)
	Find(context.Context, string, string) (*workloaddomain.WAGProvider, error)
	FindByIssuer(context.Context, string, string) ([]workloaddomain.WAGProvider, error)
	Create(context.Context, workloaddomain.WAGProvider) error
	Update(context.Context, workloaddomain.WAGProvider) (bool, error)
	// ListLinks は対応付けを作成順に返す。filter の空の項目は絞り込みに使わない。
	ListLinks(ctx context.Context, tenantID string, filter WAGAgentLinkFilter) ([]workloaddomain.WAGAgentLink, error)
	// LinksForSubject は、発行元の対応付けのうち、subject の個別の対応付けとすべての条件を返す。
	LinksForSubject(ctx context.Context, tenantID, providerID, subject string) ([]workloaddomain.WAGAgentLink, error)
	// 次の三つは、対応付けの変更と同じ確定で発行元の設定バージョンを進める。
	// CreateLink は発行元がなければ偽を、UpdateLink と DeleteLink は対応付けがなければ nil を返す。
	CreateLink(context.Context, workloaddomain.WAGAgentLink) (bool, error)
	UpdateLink(ctx context.Context, tenantID, id string, update WAGAgentLinkUpdate, at time.Time) (*workloaddomain.WAGAgentLink, error)
	DeleteLink(ctx context.Context, tenantID, id string) (*workloaddomain.WAGAgentLink, error)
	CommitRedemption(context.Context, workloaddomain.VerifiedWAG, time.Time) (workloaddomain.WAGCommitResult, error)
}

type WAGAgentLinkFilter struct {
	ProviderID string
	AgentID    string
}

// WAGAgentLinkUpdate の nil の項目は、保存済みの値を保つ。
type WAGAgentLinkUpdate struct {
	AgentID *string
	Enabled *bool
}
