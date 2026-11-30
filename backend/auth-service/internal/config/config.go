package config

import (
	"strings"

	"avtoplaneta/pkg/env"
)

// Config содержит конфигурационные параметры приложения
type Config struct {
	DatabaseURL            string
	SessionSecret          string
	NodeEnv                string
	Port                   string
	AllowedOrigins         string
	TrustedProxies         string
	PartsServiceURL        string
	PartsGRPCAddr          string
	JWTSecret              string
	RedisURL               string
	GoogleClientID         string
	GoogleAllowedClientIDs string
}

// LoadConfig загружает конфигурацию из переменных окружения
func LoadConfig() *Config {
	sessionSecret := env.String("SESSION_SECRET", "CHANGE_THIS_IN_PRODUCTION_TO_A_SECURE_RANDOM_KEY_32_CHARS_MIN")
	return &Config{
		DatabaseURL:            env.String("DATABASE_URL", "host=localhost user=postgres password=postgres dbname=avtoplaneta port=5432 sslmode=disable"),
		SessionSecret:          sessionSecret,
		NodeEnv:                env.String("NODE_ENV", "development"),
		Port:                   env.String("PORT", "8083"),
		AllowedOrigins:         env.String("ALLOWED_ORIGINS", ""),
		TrustedProxies:         env.String("TRUSTED_PROXIES", "127.0.0.1/32,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"),
		PartsServiceURL:        env.String("PARTS_SERVICE_URL", "http://localhost:8081"),
		PartsGRPCAddr:          env.String("PARTS_GRPC_ADDR", "localhost:9081"),
		JWTSecret:              env.String("JWT_SECRET", sessionSecret),
		RedisURL:               env.String("REDIS_URL", ""),
		GoogleClientID:         env.String("GOOGLE_CLIENT_ID", ""),
		GoogleAllowedClientIDs: env.String("GOOGLE_ALLOWED_CLIENT_IDS", ""),
	}
}

// TrustedProxyList возвращает список CIDR доверенных прокси-серверов.
func (c *Config) TrustedProxyList() []string {
	raw := "127.0.0.1/32,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"
	if c != nil && strings.TrimSpace(c.TrustedProxies) != "" {
		raw = c.TrustedProxies
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
