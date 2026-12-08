// Package service_test 是 service 层的外部测试包（T2）：只用导出符号，不碰内部实现。
package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ccnuzw/agrilysis/internal/service"
)

// stubPinger 是可控的探活器：err 为 nil 表示组件可用。
type stubPinger struct {
	err error
}

func (s stubPinger) Ping(context.Context) error { return s.err }

func TestReadinessAllOK(t *testing.T) {
	svc := service.NewReadinessService(
		service.Dependency{Name: "db", Pinger: stubPinger{}},
		service.Dependency{Name: "cache", Pinger: stubPinger{}},
	)

	report := svc.Check(context.Background())
	if !report.OK() {
		t.Fatalf("全部可用时应为 ok，实际 %s", report.Status)
	}
	if len(report.Components) != 2 {
		t.Fatalf("期望 2 路结果，实际 %d", len(report.Components))
	}
	if len(report.Skipped) != 0 {
		t.Errorf("不该有跳过的依赖，实际 %v", report.Skipped)
	}
}

// 探活不能短路：两路都坏了要一次说清，别让运维修一个重启一次。
func TestReadinessReportsEveryFailure(t *testing.T) {
	svc := service.NewReadinessService(
		service.Dependency{Name: "db", Pinger: stubPinger{err: errors.New("数据库 ping 失败: 连接超时")}},
		service.Dependency{Name: "cache", Pinger: stubPinger{err: errors.New("缓存 ping 失败: 拒绝连接")}},
	)

	report := svc.Check(context.Background())
	if report.OK() {
		t.Fatal("有依赖不可用时应为 degraded")
	}
	for _, c := range report.Components {
		if c.OK {
			t.Errorf("%s 应该是失败的", c.Name)
		}
		if c.Detail == "" {
			t.Errorf("%s 失败时必须带原因，否则日志里查不到", c.Name)
		}
	}
}

// 没配 Redis 的本地开发不该整片判红：跳过并单独列出来，而不是当成「检查过且正常」。
func TestReadinessSkipsUnconfigured(t *testing.T) {
	svc := service.NewReadinessService(
		service.Dependency{Name: "db", Pinger: stubPinger{}},
		service.Dependency{Name: "cache"},
	)

	report := svc.Check(context.Background())
	if !report.OK() {
		t.Fatalf("未配置的依赖不该让整体判红，实际 %s", report.Status)
	}
	if len(report.Components) != 1 || report.Components[0].Name != "db" {
		t.Errorf("Components 应只含已配置的依赖，实际 %v", report.Components)
	}
	if len(report.Skipped) != 1 || report.Skipped[0] != "cache" {
		t.Errorf("cache 应出现在 skipped 里，实际 %v", report.Skipped)
	}
}

func TestSummary(t *testing.T) {
	healthy := service.NewReadinessService(service.Dependency{Name: "db", Pinger: stubPinger{}})
	if got := service.Summary(healthy.Check(context.Background())); got != "全部依赖正常" {
		t.Errorf("全正常时文案不对: %s", got)
	}

	broken := service.NewReadinessService(
		service.Dependency{Name: "db", Pinger: stubPinger{err: errors.New("x")}},
		service.Dependency{Name: "cache", Pinger: stubPinger{err: errors.New("y")}},
	)
	if got := service.Summary(broken.Check(context.Background())); got != "依赖不可用：db、cache" {
		t.Errorf("失败时文案不对: %s", got)
	}
}
