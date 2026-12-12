// Package config 负责加载配置并处理环境变量覆盖。
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 是应用的完整配置。
type Config struct {
	Env      string   `mapstructure:"env"`
	Server   Server   `mapstructure:"server"`
	Database Database `mapstructure:"database"`
	Redis    Redis    `mapstructure:"redis"`
	Auth     Auth     `mapstructure:"auth"`
	Security Security `mapstructure:"security"`
	Log      Log      `mapstructure:"log"`
}

// Server 是 HTTP 服务配置。
type Server struct {
	// Port 是监听端口。
	Port int `mapstructure:"port"`
	// Mode 是 gin 运行模式：debug / release。
	Mode string `mapstructure:"mode"`
	// AllowOrigins 是允许跨域的来源列表，空表示不做跨域限制（仅本地开发）。
	AllowOrigins []string `mapstructure:"allow_origins"`
}

// Database 是数据库配置。
type Database struct {
	// DSN 是 PostgreSQL 连接串，禁止写进版本库。
	DSN string `mapstructure:"dsn"`
	// AutoMigrate 仅用于开发环境；生产由 migrations/ 的 SQL 决定结构（G7）。
	AutoMigrate bool `mapstructure:"auto_migrate"`
	// AllowNewerSchema 为真时，库里存在本程序没有的迁移也照常启动（回滚到旧版本时用）。
	AllowNewerSchema bool `mapstructure:"allow_newer_schema"`
	// MaxIdleConns 是空闲连接数上限。
	MaxIdleConns int `mapstructure:"max_idle_conns"`
	// MaxOpenConns 是同时打开的连接数上限，要小于数据库侧的 max_connections。
	MaxOpenConns int `mapstructure:"max_open_conns"`
	// ConnMaxLifetime 是单条连接的最长存活时间，避免被中间设备静默断开。
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
	// SlowThreshold 是慢查询阈值，超过就按 warn 记一条。
	SlowThreshold time.Duration `mapstructure:"slow_threshold"`
	// LogLevel 是 GORM 的日志级别：silent / error / warn / info。
	LogLevel string `mapstructure:"log_level"`
}

// Redis 是缓存配置。
type Redis struct {
	// Enabled 为假时不连接缓存，依赖它的能力自行降级。
	Enabled bool `mapstructure:"enabled"`
	// Addr 形如 127.0.0.1:6379。
	Addr string `mapstructure:"addr"`
	// Password 为空表示不需要密码，走 config.local.yaml 或环境变量注入。
	Password string `mapstructure:"password"`
	// DB 是逻辑库编号。
	DB int `mapstructure:"db"`
}

// RateLimit 是登录/注册限流配置。
type RateLimit struct {
	// Enabled 为假时关闭限流。
	Enabled bool `mapstructure:"enabled"`
	// Window 是计数窗口。
	Window time.Duration `mapstructure:"window"`
	// MaxAttempts 是窗口内允许的尝试次数。
	MaxAttempts int `mapstructure:"max_attempts"`
	// BlockDuration 是超限后的冷却时间。
	BlockDuration time.Duration `mapstructure:"block_duration"`
}

// Auth 是登录与令牌配置。
type Auth struct {
	// Secret 是签发 JWT 的密钥，至少 32 字节。生产环境必须由环境变量注入。
	Secret string `mapstructure:"secret"`
	// AccessTTL 是访问令牌有效期。
	AccessTTL time.Duration `mapstructure:"access_ttl"`
	// Issuer 是签发者标识，校验时比对，避免拿别的系统的 token 混进来。
	Issuer string `mapstructure:"issuer"`
	// RateLimit 控制登录/注册限流。
	RateLimit RateLimit `mapstructure:"rate_limit"`
}

// Security 是敏感数据加密配置。
//
// 加密主密钥与 auth.secret（JWT 签名）刻意分离：轮换令牌密钥不能波及已落库的密文，
// 否则历史模型供应商 APIKey 会全部解不开。
type Security struct {
	// EncryptionKey 是加密落库敏感字段（如供应商 APIKey）的主密钥，至少 32 字节。
	// 非 debug 环境必须由环境变量 APP_SECURITY_ENCRYPTION_KEY 注入。
	// 轮换它会解不开历史密文；当前没有多版本密钥环，换钥后需重新填写供应商 API Key。
	EncryptionKey string `mapstructure:"encryption_key"`
}

// Log 是日志配置。
type Log struct {
	// Level 取 debug / info / warn / error。
	Level string `mapstructure:"level"`
	// Format 取 json / text。
	Format string `mapstructure:"format"`
}

// Load 读取配置文件并应用环境变量覆盖。
//
// 优先级：环境变量（APP_ 前缀） > config.local.yaml > 传入的配置文件 > 内置默认值。
// 环境变量的写法是大写路径、点换下划线，例如 server.port 对应 APP_SERVER_PORT。
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetEnvPrefix("APP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	setDefaults(v)

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("读取配置文件 %s 失败: %w", path, err)
	}

	// 本地私有配置与传入文件同目录、固定名 config.local.yaml（已 gitignore）。
	if local := localPath(path); local != "" {
		v.SetConfigFile(local)
		if err := v.MergeInConfig(); err != nil {
			return nil, fmt.Errorf("合并本地配置 %s 失败: %w", local, err)
		}
	}

	// viper 的 AutomaticEnv 对 Unmarshal 不生效，必须对每个已知键显式 BindEnv，
	// 否则 APP_SERVER_PORT 这类覆盖会被静默忽略。
	for _, key := range v.AllKeys() {
		if err := v.BindEnv(key); err != nil {
			return nil, fmt.Errorf("绑定环境变量 %s 失败: %w", key, err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("解析配置失败: %w", err)
	}
	return &cfg, nil
}

// localPath 返回同目录下 config.local.yaml 的路径；文件不存在或传入的就是它时返回空串。
func localPath(path string) string {
	local := filepath.Join(filepath.Dir(path), "config.local.yaml")
	if filepath.Clean(path) == filepath.Clean(local) {
		return ""
	}
	if _, err := os.Stat(local); err != nil {
		return ""
	}
	return local
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("env", "dev")
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.mode", "debug")
	v.SetDefault("server.allow_origins", []string{})
	v.SetDefault("database.auto_migrate", false)
	v.SetDefault("database.allow_newer_schema", false)
	v.SetDefault("database.max_idle_conns", 10)
	v.SetDefault("database.max_open_conns", 50)
	v.SetDefault("database.conn_max_lifetime", "1h")
	v.SetDefault("database.slow_threshold", "200ms")
	v.SetDefault("database.log_level", "warn")
	v.SetDefault("redis.enabled", false)
	v.SetDefault("redis.addr", "127.0.0.1:6379")
	v.SetDefault("redis.db", 0)
	// 必须给 secret 一个默认值（空串），否则这个键不进 AllKeys，APP_AUTH_SECRET 会被静默忽略。
	v.SetDefault("auth.secret", "")
	v.SetDefault("auth.access_ttl", "24h")
	v.SetDefault("auth.issuer", "agrilysis")
	v.SetDefault("auth.rate_limit.enabled", true)
	v.SetDefault("auth.rate_limit.window", "5m")
	v.SetDefault("auth.rate_limit.max_attempts", 10)
	v.SetDefault("auth.rate_limit.block_duration", "15m")
	// 同 auth.secret：必须给默认空串，否则该键不进 AllKeys，APP_SECURITY_ENCRYPTION_KEY 会被静默忽略。
	v.SetDefault("security.encryption_key", "")
	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "json")
}
