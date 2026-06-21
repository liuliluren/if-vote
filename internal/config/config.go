package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds all configuration for the application
type Config struct {
	// Server configuration
	HTTPServerPort string
	GRPCServerPort string
	MetricsPort    string

	// Redis configuration
	RedisAddr     string
	RedisPassword string
	RedisDB       int
	RedisPoolSize int

	// gRPC configuration
	GRPCServerAddr  string
	GRPCServiceName string

	// Application configuration
	VoteTopics      []string
	IdempotencyTTL  time.Duration
	RateLimitPerSec int

	// Kubernetes configuration
	K8sNamespace string
	PodName      string
}

// Load creates a Config from environment variables with sensible defaults
func Load() *Config {
	cfg := &Config{
		HTTPServerPort:  getEnv("HTTP_SERVER_PORT", "8080"),
		GRPCServerPort:  getEnv("GRPC_SERVER_PORT", "50051"),
		MetricsPort:     getEnv("METRICS_PORT", "9090"),
		RedisAddr:       getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:   getEnv("REDIS_PASSWORD", ""),
		RedisDB:         getEnvInt("REDIS_DB", 0),
		RedisPoolSize:   getEnvInt("REDIS_POOL_SIZE", 20),
		GRPCServerAddr:  getEnv("GRPC_SERVER_ADDR", "localhost:50051"),
		GRPCServiceName: getEnv("GRPC_SERVICE_NAME", "grpcserver"),
		VoteTopics:      []string{"golang", "kubernetes", "microservices"},
		IdempotencyTTL:  time.Duration(getEnvInt("IDEMPOTENCY_TTL_SECONDS", 3600)) * time.Second,
		RateLimitPerSec: getEnvInt("RATE_LIMIT_PER_SEC", 100),
		K8sNamespace:    getEnv("K8S_NAMESPACE", "default"),
		PodName:         getEnv("POD_NAME", "unknown"),
	}
	return cfg
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}
