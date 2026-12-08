package service

import (
	"context"
	"fmt"
	"strings"
)

// Pinger 是可探活的底层组件（数据库、缓存）。
//
// 接口声明在 service（A2）：本层只关心「能不能连上」，不关心用的是 PostgreSQL 还是别的。
type Pinger interface {
	// Ping 检查组件可用性，失败时返回原因。
	Ping(ctx context.Context) error
}

// Dependency 是一路需要探活的依赖。
type Dependency struct {
	// Name 是展示给运维的名字，例如 db、cache。
	Name string
	// Pinger 为 nil 表示这次部署没配这路依赖。
	Pinger Pinger
}

// Component 是一路依赖的探活结果。
type Component struct {
	// Name 是依赖名。
	Name string `json:"name"`
	// OK 为真表示这路可用。
	OK bool `json:"ok"`
	// Detail 是失败原因；正常时为空，不把内部细节白送给外网。
	Detail string `json:"detail,omitempty"`
}

// Report 是一次就绪检查的完整结果。
type Report struct {
	// Status 为 ok 或 degraded。
	Status string `json:"status"`
	// Components 是已配置依赖的检查结果。
	Components []Component `json:"components"`
	// Skipped 是这次没有检查的依赖（没配置），单独列出来免得被当成「检查过且正常」。
	Skipped []string `json:"skipped,omitempty"`
}

// OK 表示所有已配置的依赖都可用。
func (r Report) OK() bool {
	return r.Status == "ok"
}

// ReadinessService 汇总各依赖的可用性，供 /api/v1/ready 使用。
//
// 与 liveness（/health）分开：进程活着不代表能干活，
// 依赖挂了要让负载均衡把流量摘走，而不是重启一个没问题的进程。
type ReadinessService struct {
	deps []Dependency
}

// NewReadinessService 按传入顺序构造就绪检查；顺序决定输出顺序。
func NewReadinessService(deps ...Dependency) *ReadinessService {
	return &ReadinessService{deps: deps}
}

// Check 逐个探活。
//
// 不短路：一次把问题全报出来，运维不用修一个重启一次。
// 没配置的依赖直接跳过 —— 本地只起后端时不该因为「没装 Redis」就整片判红。
func (s *ReadinessService) Check(ctx context.Context) Report {
	report := Report{Status: "ok", Components: make([]Component, 0, len(s.deps))}
	for _, dep := range s.deps {
		if dep.Pinger == nil {
			report.Skipped = append(report.Skipped, dep.Name)
			continue
		}
		c := probe(ctx, dep)
		if !c.OK {
			report.Status = "degraded"
		}
		report.Components = append(report.Components, c)
	}
	return report
}

// Summary 把不可用的依赖名拼成一句给用户看的提示，用作 503 的 msg。
func Summary(report Report) string {
	names := make([]string, 0, len(report.Components))
	for _, c := range report.Components {
		if !c.OK {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		return "全部依赖正常"
	}
	return fmt.Sprintf("依赖不可用：%s", strings.Join(names, "、"))
}

// probe 探活一路依赖，把失败原因收进 Detail。
func probe(ctx context.Context, dep Dependency) Component {
	if err := dep.Pinger.Ping(ctx); err != nil {
		return Component{Name: dep.Name, OK: false, Detail: err.Error()}
	}
	return Component{Name: dep.Name, OK: true}
}
