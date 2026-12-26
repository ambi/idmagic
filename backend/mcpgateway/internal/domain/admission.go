package domain

import (
	"sync"
	"time"
)

// Refusal は要求を受け付けない理由である (REQ-MCPGATEWAY-040)。空文字列は受け付けたことを表す。
type Refusal string

const (
	Admitted Refusal = ""
	// RefusedGatewayBusy は台の全体の同時の要求が上限にあることを表す。
	RefusedGatewayBusy Refusal = "gateway_busy"
	// RefusedTenantBusy はテナントの同時の要求が上限にあることを表す。
	RefusedTenantBusy Refusal = "tenant_busy"
	// RefusedTooManyRequests は公開パスの窓の回数を超えたことを表す。
	RefusedTooManyRequests Refusal = "too_many_requests"
)

// Slots は同時に進める要求の数の上限である。
type Slots struct {
	mu        sync.Mutex
	max, used int
}

// NewSlots は max 件までを受け付ける。
func NewSlots(limit int) *Slots { return &Slots{max: limit} }

func (s *Slots) acquire() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.used >= s.max {
		return false
	}
	s.used++
	return true
}

func (s *Slots) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.used--
}

// RequestWindow は鍵ごとに固定の窓で要求の回数を数える。プロセスのメモリーに持ち、台の間で共有しない。
type RequestWindow struct {
	Max    int
	Window time.Duration

	mu      sync.Mutex
	windows map[string]limitWindow
}

// Allow は回数を一つ加え、上限の中なら真を返す。超えたら、窓が終わるまでの秒数を返す。
func (c *RequestWindow) Allow(key string, now time.Time) (retryAfterSeconds int, allowed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.windows == nil {
		c.windows = map[string]limitWindow{}
	}
	window, ok := c.windows[key]
	if !ok || !now.Before(window.expiresAt) {
		// 新しい窓を始めるときに、終わった窓を忘れて鍵を溜めない。
		for other, old := range c.windows {
			if !now.Before(old.expiresAt) {
				delete(c.windows, other)
			}
		}
		window = limitWindow{expiresAt: now.Add(c.Window)}
	}
	if window.count >= c.Max {
		return int((window.expiresAt.Sub(now) + time.Second - 1) / time.Second), false
	}
	window.count++
	c.windows[key] = window
	return 0, true
}

// Admission は、一つの公開パスの要求を、台、テナント、公開パスの上限で受け付ける (REQ-MCPGATEWAY-040)。
type Admission struct {
	Gateway, Tenant *Slots
	Requests        *RequestWindow
	PublicPath      string
}

// Admit は要求を受け付け、終わりに呼ぶ関数を返す。拒んだときは何も占有しない。
func (a Admission) Admit(now time.Time) (release func(), refusal Refusal, retryAfterSeconds int) {
	if !a.Tenant.acquire() {
		return nil, RefusedTenantBusy, 0
	}
	if !a.Gateway.acquire() {
		a.Tenant.release()
		return nil, RefusedGatewayBusy, 0
	}
	release = func() {
		a.Gateway.release()
		a.Tenant.release()
	}
	if retryAfter, allowed := a.Requests.Allow(a.PublicPath, now); !allowed {
		release()
		return nil, RefusedTooManyRequests, retryAfter
	}
	return release, Admitted, 0
}
