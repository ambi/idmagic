package usecases

import (
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func emit(sink func(spec.DomainEvent), event spec.DomainEvent) {
	if sink != nil {
		sink(event)
	}
}

func adminNow(now time.Time) time.Time {
	if now.IsZero() {
		return clock.Now()
	}
	return now.UTC()
}
