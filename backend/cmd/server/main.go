// Command server 是后端服务入口。
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/ccnuzw/agrilysis/internal/config"
	"github.com/ccnuzw/agrilysis/internal/initialize"
)

func main() {
	configPath := flag.String("c", "configs/config.example.yaml", "配置文件路径")
	flag.Parse()

	if err := run(*configPath); err != nil {
		// 启动期错误不可恢复：写 stderr 后以非零码退出，交给容器或进程管理器重启（E5）。
		fmt.Fprintf(os.Stderr, "启动失败: %v\n", err)
		os.Exit(1)
	}
}

// run 串起「加载配置 → 构造应用 → 运行」三步，拆出来是为了将来能直接写启动测试。
func run(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	app, err := initialize.New(cfg)
	if err != nil {
		return err
	}
	return app.Run()
}
