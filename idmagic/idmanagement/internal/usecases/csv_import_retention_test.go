package usecases_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	idmports "github.com/ambi/idmagic/idmagic/idmanagement/internal/ports"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
)

//spec:covers REQ-IDMANAGEMENT-080: 実行の期限は元の入力からの残り時間になり、期限に達すると実行コンテキストを終了する。
func TestCSVImportContextExpiresAtTheInputDeadline(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	store := csvArtifactMetadata{createdAt: now.Add(-idmusecases.CSVArtifactRetention).Add(20 * time.Millisecond)}
	ctx, cancel, err := idmusecases.CSVImportContext(context.Background(), store, "tenant", "artifact", now)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	select {
	case <-ctx.Done():
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			t.Fatalf("err=%v", ctx.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("入力の期限で実行を終了しなかった")
	}
}

// csvArtifactMetadata は、delay の後に、createdAt に作られた空の成果物を返す。
type csvArtifactMetadata struct {
	idmports.CSVArtifactStore
	createdAt time.Time
	delay     time.Duration
}

func (s csvArtifactMetadata) OpenCSVArtifact(context.Context, string, string) (io.ReadCloser, idmports.CSVArtifact, error) {
	time.Sleep(s.delay)
	return io.NopCloser(strings.NewReader("")), idmports.CSVArtifact{CreatedAt: s.createdAt}, nil
}

//spec:covers REQ-IDMANAGEMENT-080: メタデータの取得が入力の残り時間を超えた後に、実行の猶予を追加しない。
func TestCSVImportContextIncludesMetadataLookupInItsDeadline(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	store := csvArtifactMetadata{createdAt: now.Add(-idmusecases.CSVArtifactRetention).Add(20 * time.Millisecond), delay: 40 * time.Millisecond}
	ctx, cancel, err := idmusecases.CSVImportContext(context.Background(), store, "tenant", "artifact", now)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("入力の期限を延長した: %v", ctx.Err())
	}
}
