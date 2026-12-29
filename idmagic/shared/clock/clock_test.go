package clock_test

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
)

func TestNowHasNoFinerPrecisionThanTheDatabase(t *testing.T) {
	now := clock.Now()
	if now.Location() != time.UTC || !now.Equal(now.Truncate(time.Microsecond)) {
		t.Fatalf("now=%v, want UTC with microsecond precision", now)
	}
}
