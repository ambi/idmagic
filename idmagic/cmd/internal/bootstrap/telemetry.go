package bootstrap

import (
	"context"
	"fmt"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/observability/telemetry_otlp"
	"github.com/ambi/idmagic/idmagic/shared/version"
)

// telemetryShutdownTimeout は、終了時に残りを送信する期限である。コレクターの停止中にプロセスの終了を待たせない。
const telemetryShutdownTimeout = 5 * time.Second

// StartTelemetry は、observability が otel のときだけ OTLP の Provider を組み立てる。それ以外では Provider は nil である。
// 返す stop は、残りを期限まで送信して停止する。依存を閉じた後のスパンも送れるよう、最後に呼ぶ。
func StartTelemetry(ctx context.Context, observability, serviceName string) (provider *telemetry_otlp.Provider, stop func(), err error) {
	if observability != "otel" {
		return nil, func() {}, nil
	}
	provider, err = telemetry_otlp.New(ctx, serviceName, version.Get().Version)
	if err != nil {
		return nil, nil, fmt.Errorf("initialize OpenTelemetry: %w", err)
	}
	return provider, func() {
		// 停止の合図で ctx が取り消された後にも送信する。
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), telemetryShutdownTimeout)
		defer cancel()
		if err := provider.Shutdown(shutdownCtx); err != nil {
			logging.Warn(shutdownCtx, "shutdown OpenTelemetry failed", "error", err)
		}
	}, nil
}
