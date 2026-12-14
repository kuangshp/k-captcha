package captcha

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Store 保存验证码挑战；实现必须支持并发调用，并遵守 TTL 与原子消费语义。
type Store interface {
	// Set 保存数据并设置有效期；实现不得保留调用方可修改的 value 引用。
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	// Take 原子地读取并删除数据；缺失或过期返回 nil, nil，故障返回 error。
	// Redis 可使用 GETDEL；不得用分开的 GET 和 DEL 实现。
	Take(ctx context.Context, key string) ([]byte, error)
}

// MemoryStore 是可直接使用的并发安全内存存储，零值也可用，无后台协程。
// 过期条目在访问时删除，其他过期条目在后续读写中每分钟清理一次。
type MemoryStore struct {
	mu          sync.Mutex            // 保护挑战及过期清理时间。
	items       map[string]memoryItem // 仅存储答案等服务端数据，不缓存题图。
	nextCleanup time.Time             // 下一次活动触发的全量过期清理时间。
}

type memoryItem struct {
	value     []byte    // 存储时复制的数据。
	expiresAt time.Time // 该挑战的失效时间。
}

// NewMemoryStore 创建独立内存存储；多进程部署应注入共享外部存储。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{}
}

// Set 保存数据副本及 TTL；无效 TTL 不写入存储。
func (s *MemoryStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if ttl <= 0 {
		return errors.New("captcha: TTL must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.cleanup(now)
	if s.items == nil {
		s.items = make(map[string]memoryItem)
	}
	s.items[key] = memoryItem{value: append([]byte(nil), value...), expiresAt: now.Add(ttl)}
	return nil
}

// Take 在同一把锁内删除并返回未过期数据，确保一个挑战最多被消费一次。
func (s *MemoryStore) Take(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.cleanup(now)
	item, ok := s.items[key]
	delete(s.items, key)
	if !ok || !now.Before(item.expiresAt) {
		return nil, nil
	}
	return item.value, nil
}

// cleanup 在有活动时定期释放无人访问的过期挑战，不创建需关闭的后台任务。
func (s *MemoryStore) cleanup(now time.Time) {
	if now.Before(s.nextCleanup) {
		return
	}
	for key, item := range s.items {
		if !now.Before(item.expiresAt) {
			delete(s.items, key)
		}
	}
	s.nextCleanup = now.Add(time.Minute)
}
