// Package config 从环境变量读取进程级配置与首次启动种子值。
// 运行时业务配置（模型/QQ/保留期）以 settings 表为准，环境变量只在对应键不存在时写入（见 settings.Seed）。
package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	DataDir    string
	ListenAddr string

	// 首次启动种子值（可全部为空）
	LLMBaseURL string
	LLMAPIKey  string
	LLMModel   string
	LLMEffort  string

	QQAppID     string
	QQAppSecret string
}

func FromEnv() (*Config, error) {
	cfg := &Config{
		DataDir:     os.Getenv("DATA_DIR"),
		ListenAddr:  envDefault("LISTEN_ADDR", ":8080"),
		LLMBaseURL:  os.Getenv("LLM_BASE_URL"),
		LLMAPIKey:   os.Getenv("LLM_API_KEY"),
		LLMModel:    os.Getenv("LLM_MODEL"),
		LLMEffort:   os.Getenv("LLM_EFFORT"),
		QQAppID:     os.Getenv("QQ_APP_ID"),
		QQAppSecret: os.Getenv("QQ_APP_SECRET"),
	}
	if cfg.DataDir == "" {
		return nil, fmt.Errorf("DATA_DIR is required")
	}
	if cfg.LLMEffort != "" {
		switch cfg.LLMEffort {
		case "off", "low", "medium", "high":
		default:
			return nil, fmt.Errorf("LLM_EFFORT must be one of off|low|medium|high, got %q", cfg.LLMEffort)
		}
	}
	return cfg, nil
}

func envDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// IntDefault 解析整型环境变量，失败或缺失返回默认值（用于种子值容错）。
func IntDefault(key string, def int64) int64 {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return def
}
