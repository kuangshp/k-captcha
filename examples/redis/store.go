// Package redisstore 演示如何仅实现两个方法接入 Redis，无需修改验证码库。
package redisstore

import (
	"context"
	"errors"
	"time"

	captcha "github.com/kuangshp/k-captcha"
	"github.com/redis/go-redis/v9"
)

// RedisStore 使用调用方管理的 Redis 连接；需要 Redis 6.2+ 的 GETDEL 命令。
type RedisStore struct {
	Client *redis.Client // 外部初始化并管理生命周期的 Redis 客户端。
}

var _ captcha.Store = RedisStore{}

// Set 将挑战数据和有效期一次写入 Redis。
func (s RedisStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return s.Client.Set(ctx, key, value, ttl).Err()
}

// Take 使用 GETDEL 原子消费；过期或不存在映射为库要求的 nil, nil。
func (s RedisStore) Take(ctx context.Context, key string) ([]byte, error) {
	value, err := s.Client.GetDel(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	return value, err
}
