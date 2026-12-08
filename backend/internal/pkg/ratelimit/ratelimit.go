// Package ratelimit 提供固定窗口限流。
//
// 接口只暴露 Allow：调用方不关心计数存在内存还是 Redis。依赖不可用时由调用方决定
// 放行还是拒绝；本包的实现不会自己吞掉错误。
package ratelimit

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter 是限流器的最小接口。
type Limiter interface {
	// Allow 判断 key 是否还能继续请求；不允许时返回建议等待时长。
	Allow(ctx context.Context, key string) (bool, time.Duration, error)
}

// Memory 是进程内固定窗口限流器，适合单实例部署。
type Memory struct {
	mu      sync.Mutex
	window  time.Duration
	max     int
	entries map[string]*bucket
	calls   int
}

type bucket struct {
	count int
	reset time.Time
}

// NewMemory 构造进程内限流器。
func NewMemory(window time.Duration, limit int) *Memory {
	if window <= 0 {
		window = 5 * time.Minute
	}
	if limit <= 0 {
		limit = 10
	}
	return &Memory{window: window, max: limit, entries: make(map[string]*bucket)}
}

// Allow 实现 Limiter。
func (m *Memory) Allow(_ context.Context, key string) (bool, time.Duration, error) {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()

	m.calls++
	// 每 256 次请求顺手清理一次过期桶，避免用户名维度把内存撑大。
	if m.calls%256 == 0 {
		for k, b := range m.entries {
			if now.After(b.reset) {
				delete(m.entries, k)
			}
		}
	}

	b, ok := m.entries[key]
	if !ok || now.After(b.reset) {
		m.entries[key] = &bucket{count: 1, reset: now.Add(m.window)}
		return true, 0, nil
	}
	if b.count >= m.max {
		return false, b.reset.Sub(now), nil
	}
	b.count++
	return true, 0, nil
}

// Redis 是跨实例共享的固定窗口限流器。
type Redis struct {
	client *redis.Client
	window time.Duration
	max    int
}

// NewRedis 构造 Redis 限流器。
func NewRedis(client *redis.Client, window time.Duration, limit int) *Redis {
	if window <= 0 {
		window = 5 * time.Minute
	}
	if limit <= 0 {
		limit = 10
	}
	return &Redis{client: client, window: window, max: limit}
}

// Allow 实现 Limiter。
func (r *Redis) Allow(ctx context.Context, key string) (bool, time.Duration, error) {
	redisKey := "ratelimit:" + key
	count, err := r.client.Incr(ctx, redisKey).Result()
	if err != nil {
		return false, 0, err
	}
	if count == 1 {
		if err := r.client.Expire(ctx, redisKey, r.window).Err(); err != nil {
			return false, 0, err
		}
	}
	if count > int64(r.max) {
		ttl, err := r.client.TTL(ctx, redisKey).Result()
		if err != nil {
			return false, 0, err
		}
		if ttl < 0 {
			ttl = r.window
		}
		return false, ttl, nil
	}
	return true, 0, nil
}
