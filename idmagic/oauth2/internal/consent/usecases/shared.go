package usecases

import (
	"time"

	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
)

var emit = oauthusecases.Emit

func adminNow(now time.Time) time.Time {
	if now.IsZero() {
		return clock.Now()
	}
	return now.UTC()
}
