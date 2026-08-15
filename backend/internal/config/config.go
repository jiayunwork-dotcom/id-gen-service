package config

import (
	"os"
	"strconv"
)

type Config struct {
	DB     DBConfig
	Redis  RedisConfig
	Server ServerConfig
}

type DBConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	Name     string
}

type RedisConfig struct {
	Host string
	Port int
}

type ServerConfig struct {
	HTTPPort int
	GRPCPort int
	NodeIP   string
}

func Load() *Config {
	return &Config{
		DB: DBConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnvInt("DB_PORT", 5432),
			User:     getEnv("DB_USER", "idgen"),
			Password: getEnv("DB_PASSWORD", "idgen123"),
			Name:     getEnv("DB_NAME", "idgen"),
		},
		Redis: RedisConfig{
			Host: getEnv("REDIS_HOST", "localhost"),
			Port: getEnvInt("REDIS_PORT", 6379),
		},
		Server: ServerConfig{
			HTTPPort: getEnvInt("SERVER_HTTP_PORT", 8080),
			GRPCPort: getEnvInt("SERVER_GRPC_PORT", 9090),
			NodeIP:   getEnv("NODE_IP", "127.0.0.1"),
		},
	}
}

func getEnv(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultValue
}
