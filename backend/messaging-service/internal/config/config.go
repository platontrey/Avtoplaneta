package config

import (
	"os"

	"avtoplaneta/pkg/env"
)

// Config содержит конфигурацию messaging-service
type Config struct {
	Port                string
	GRPCPort            string
	DatabaseURL         string
	RedisURL            string
	RedisPassword       string
	AuthGRPCAddr        string
	AuthServiceURL      string
	MessagingServiceURL string
	DromSessionFile     string
	LogLevel            string
	LogFormat           string
	NodeEnv             string
}

// LoadConfig загружает конфигурацию из переменных окружения
func LoadConfig() *Config {
	authGRPCAddr := os.Getenv("AUTH_GRPC_ADDR")
	if authGRPCAddr == "" {
		authGRPCAddr = env.String("AUTH_SERVICE_GRPC_URL", "auth-service:9083")
	}

	authServiceURL := os.Getenv("AUTH_SERVICE_URL")
	if authServiceURL == "" {
		authServiceURL = env.String("GATEWAY_URL", "http://auth-service:8083")
	}

	return &Config{
		Port:                env.String("PORT", "8084"),
		GRPCPort:            env.String("GRPC_PORT", "9084"),
		DatabaseURL:         env.FirstNonEmpty([]string{"MESSAGING_DATABASE_URL", "DATABASE_URL"}, "host=localhost user=postgres dbname=autoplanet port=5432 sslmode=disable"),
		RedisURL:            env.String("REDIS_URL", "localhost:6379"),
		RedisPassword:       env.String("REDIS_PASSWORD", ""),
		AuthGRPCAddr:        authGRPCAddr,
		AuthServiceURL:      authServiceURL,
		MessagingServiceURL: env.String("MESSAGING_SERVICE_URL", "http://localhost:8084"),
		DromSessionFile:     env.String("DROM_SESSION_FILE", "drom_session.json"),
		LogLevel:            os.Getenv("LOG_LEVEL"),
		LogFormat:           os.Getenv("LOG_FORMAT"),
		NodeEnv:             os.Getenv("NODE_ENV"),
	}
}
