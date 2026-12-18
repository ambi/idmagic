package rules

import "sync"

// maxCachedSets は Cache が保つ集合の数である。超えたら全部を捨てて作り直す。
// 同じ版の集合はテナントや接続先をまたいで共有してよい。版は内容だけから決まるからである。
const maxCachedSets = 256

// Cache は規則の版ごとにコンパイル済みの集合を保つ。保存した規則を要求ごとに読む
// マネージド型の Gateway が、式を要求ごとにコンパイルしないために使う。
type Cache struct {
	mu   sync.Mutex
	sets map[string]*Set
}

// Get は規則の集合を返す。同じ内容の規則には同じ集合を返し、内容が変われば作り直す。
func (c *Cache) Get(tools map[string]ToolRule) (*Set, error) {
	canonical := make(map[string]ToolRule, len(tools))
	for name, rule := range tools {
		canonical[name] = canonicalRule(rule)
	}
	key := version(canonical)
	c.mu.Lock()
	set, ok := c.sets[key]
	c.mu.Unlock()
	if ok {
		return set, nil
	}
	set, err := New(tools)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sets == nil || len(c.sets) >= maxCachedSets {
		c.sets = make(map[string]*Set)
	}
	c.sets[key] = set
	return set, nil
}
