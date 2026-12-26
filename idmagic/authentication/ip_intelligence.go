package authentication

import (
	"context"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/intelligence_file"
)

// ipIntelligenceReloadInterval は、IP の情報のファイルの変化を確かめる間隔である
// (REQ-AUTHENTICATION-055 は 2 分以内の読み直しを求める)。
const ipIntelligenceReloadInterval = time.Minute

// ConfigureIPIntelligence は起動時だけに呼び、運用者が置いた IP の情報のファイルを読み込む。
// 返す watch は、ctx が終わるまでファイルの変化を読み直す。ファイルを設定しなければ nil を返す。
func (m *Module) ConfigureIPIntelligence(databasePaths []string, torExitListPath string) (watch func(context.Context), err error) {
	if len(databasePaths) == 0 && torExitListPath == "" {
		return nil, nil //nolint:nilnil // ファイルを設定しない構成では、監視するものがない。
	}
	store, err := intelligence_file.Open(databasePaths, torExitListPath)
	if err != nil {
		return nil, err
	}
	m.IPIntelligence = store
	return func(ctx context.Context) { store.Watch(ctx, ipIntelligenceReloadInterval) }, nil
}
