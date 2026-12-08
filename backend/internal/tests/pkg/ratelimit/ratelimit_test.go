// Package ratelimit_test 校验进程内固定窗口限流。
package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/ccnuzw/agrilysis/internal/pkg/ratelimit"
)

func TestMemoryAllowsThenBlocks(t *testing.T) {
	limiter := ratelimit.NewMemory(50*time.Millisecond, 2)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		allowed, _, err := limiter.Allow(ctx, "k")
		if err != nil || !allowed {
			t.Fatalf("第 %d 次应放行: %v %v", i+1, allowed, err)
		}
	}
	allowed, retry, err := limiter.Allow(ctx, "k")
	if err != nil {
		t.Fatalf("限流器返回错误: %v", err)
	}
	if allowed {
		t.Fatal("超过阈值应拒绝")
	}
	if retry <= 0 {
		t.Errorf("应返回建议等待时长，实际 %v", retry)
	}

	time.Sleep(60 * time.Millisecond)
	allowed, _, err = limiter.Allow(ctx, "k")
	if err != nil || !allowed {
		t.Fatalf("窗口过期后应重新放行: %v %v", allowed, err)
	}
}

func TestMemorySeparatesKeys(t *testing.T) {
	limiter := ratelimit.NewMemory(time.Minute, 1)
	ctx := context.Background()
	if allowed, _, _ := limiter.Allow(ctx, "a"); !allowed {
		t.Fatal("a 首次应放行")
	}
	if allowed, _, _ := limiter.Allow(ctx, "b"); !allowed {
		t.Fatal("b 不应被 a 的计数影响")
	}
}
