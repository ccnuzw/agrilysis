package initialize

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/ccnuzw/agrilysis/internal/config"
)

// redisPingTimeout 是启动时 PING 的超时，连不上就失败。
const redisPingTimeout = 3 * time.Second

// NewRedis 按配置连接 Redis。
//
// redis.enabled 为假时返回 (nil, nil)，调用方据此降级 ——
// 缓存永远是「有则更快、没也能跑」的东西，不该让服务起不来。
func NewRedis(cfg config.Redis, log *slog.Logger) (*redis.Client, error) {
	if !cfg.Enabled {
		return nil, nil
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	// redigo 也是懒连接，PING 一次把「地址写错」在启动时暴露出来。
	ctx, cancel := context.WithTimeout(context.Background(), redisPingTimeout)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		log.Error("连接 Redis 失败", slog.String("addr", cfg.Addr), slog.String("err", err.Error()))
		return nil, fmt.Errorf("连接 Redis %s 失败: %w", cfg.Addr, err)
	}
	log.Info("Redis 已连接", slog.String("addr", cfg.Addr), slog.Int("db", cfg.DB))
	return rdb, nil
}
