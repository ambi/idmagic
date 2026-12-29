// Package usecases は Application の admin / account 操作を実装する。
package usecases

import (
	"errors"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

var (
	ErrInvalidSubjectType = errors.New("invalid assignment subject type")
	ErrSubjectRequired    = errors.New("assignment subject id is required")
	ErrSubjectNotFound    = errors.New("assignment subject does not exist in tenant")
	ErrInvalidVisibility  = errors.New("invalid assignment visibility")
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
