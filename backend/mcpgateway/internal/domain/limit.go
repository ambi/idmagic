package domain

import (
	"sync"
	"time"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

const (
	principalTypeAgent            = "agent"
	principalTypeExternalWorkload = "external_workload"
	// limitSweepInterval は窓を過ぎた回数を忘れる間隔である。
	limitSweepInterval = time.Minute
)

// Principal は検証したトークンの、上限の単位の値を導くクレームである。
type Principal struct {
	Subject    string
	ClientID   string
	Type       string
	AgentID    string
	AgentChain []string
	// ConnectionSubject は外部サービスの接続の本人を表すクレームの値で、クレームがなければ空である (REQ-MCPGATEWAY-036)。
	ConnectionSubject string
}

// LimitSubject は上限の単位の値を、回数の上限の表に従って導く (REQ-MCPGATEWAY-021)。
func (p Principal) LimitSubject() rules.LimitSubject {
	switch p.Type {
	case principalTypeAgent:
		return rules.LimitSubject{AgentID: p.AgentID}
	case principalTypeExternalWorkload:
		// 外部ワークロードは自律して振る舞う主体なので、Agent の単位をその不透明な主体で数える。
		return rules.LimitSubject{AgentID: p.Subject}
	}
	subject := rules.LimitSubject{UserID: p.Subject, AgentID: p.AgentID}
	if subject.AgentID == "" && len(p.AgentChain) > 0 {
		subject.AgentID = p.AgentChain[0]
	}
	return subject
}

// LimitCounter はプロセスのメモリーで上限の回数を数える (REQ-MCPGATEWAY-021)。複数台の間で共有せず、
// 再起動で回数を失う。ゼロ値で使える。
type LimitCounter struct {
	mu      sync.Mutex
	windows map[string]limitWindow
	sweepAt time.Time
}

type limitWindow struct {
	count     int
	expiresAt time.Time
}

// Exceeded は、許可した呼び出しの上限を数える順に一つずつ数え、超えた上限を返す。超えた上限より後は数えず、
// それまでに数えた回数を戻さない。
func (c *LimitCounter) Exceeded(tool string, limits []rules.Limit, subject rules.LimitSubject, now time.Time) (rules.Limit, bool) {
	counted := rules.CountedLimits(tool, limits, subject)
	if len(counted) == 0 {
		return rules.Limit{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sweep(now)
	for _, limit := range counted {
		if !c.count(limit, now) {
			return limit.Limit, true
		}
	}
	return rules.Limit{}, false
}

// count は回数を一つ増やし、max_requests 以内なら真を返す。窓を過ぎた組は新しい窓の一回目にする。
// マネージド型の共有のカウンターと同じく、超えた呼び出しも回数に含める。
func (c *LimitCounter) count(limit rules.CountedLimit, now time.Time) bool {
	if c.windows == nil {
		c.windows = map[string]limitWindow{}
	}
	window, ok := c.windows[limit.Key]
	if !ok || !now.Before(window.expiresAt) {
		window = limitWindow{expiresAt: now.Add(time.Duration(limit.Limit.WindowSeconds) * time.Second)}
	}
	window.count++
	c.windows[limit.Key] = window
	return window.count <= limit.Limit.MaxRequests
}

// sweep は窓を過ぎた組を忘れる。組の数に上限を設けず、使われなくなった組だけを解放する。
func (c *LimitCounter) sweep(now time.Time) {
	if now.Before(c.sweepAt) {
		return
	}
	for key, window := range c.windows {
		if !now.Before(window.expiresAt) {
			delete(c.windows, key)
		}
	}
	c.sweepAt = now.Add(limitSweepInterval)
}

// windowCount は回数を保持している組の数で、テストが解放を確かめるために使う。
func (c *LimitCounter) windowCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.windows)
}
