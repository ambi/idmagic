package db_memory

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication/internal/session/testing_contract"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		tenant := &tenancydomain.Tenant{ID: "tenant-a"}
		other := &tenancydomain.Tenant{ID: "tenant-b"}
		now := time.Now().UTC().Truncate(time.Microsecond)
		store := NewSessionStore()
		return testing_contract.Fixture{
			Store: store, Context: func(ctx context.Context) context.Context { return tenantports.WithTenant(ctx, tenant, "", "") },
			Other: func(ctx context.Context) context.Context { return tenantports.WithTenant(ctx, other, "", "") }, TenantA: tenant.ID, UserID: "user-1", Now: now,
		}
	})
}

func TestThrottleContract(t *testing.T) {
	testing_contract.RunThrottle(t, func(*testing.T) testing_contract.ThrottleFixture {
		tenant := &tenancydomain.Tenant{ID: "tenant-a"}
		other := &tenancydomain.Tenant{ID: "tenant-b"}
		return testing_contract.ThrottleFixture{
			New: func(configs sessionports.LoginThrottleConfigs) sessionports.LoginAttemptThrottle {
				return NewLoginAttemptThrottle(configs)
			},
			Context: func(ctx context.Context) context.Context { return tenantports.WithTenant(ctx, tenant, "", "") },
			Other:   func(ctx context.Context) context.Context { return tenantports.WithTenant(ctx, other, "", "") },
			Now:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}
