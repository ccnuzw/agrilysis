package cache

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// RedisPinger 用 Redis 探活，供就绪检查使用。
type RedisPinger struct {
	rdb *redis.Client
}

// NewRedisPinger 构造 Redis 探活器。
func NewRedisPinger(rdb *redis.Client) *RedisPinger {
	return &RedisPinger{rdb: rdb}
}

// Ping 检查 Redis 是否可用。只发 PING，不读写任何键。
func (p *RedisPinger) Ping(ctx context.Context) error {
	if err := p.rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("缓存 ping 失败: %w", err)
	}
	return nil
}
