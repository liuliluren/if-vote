package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	// Clear environment variables
	os.Clearenv()

	cfg := Load()

	if cfg.HTTPServerPort != "8080" {
		t.Errorf("expected HTTP_SERVER_PORT=8080, got %s", cfg.HTTPServerPort)
	}
	if cfg.GRPCServerPort != "50051" {
		t.Errorf("expected GRPC_SERVER_PORT=50051, got %s", cfg.GRPCServerPort)
	}
	if cfg.MetricsPort != "9090" {
		t.Errorf("expected METRICS_PORT=9090, got %s", cfg.MetricsPort)
	}
	if cfg.RedisAddr != "localhost:6379" {
		t.Errorf("expected REDIS_ADDR=localhost:6379, got %s", cfg.RedisAddr)
	}
	if cfg.RedisDB != 0 {
		t.Errorf("expected REDIS_DB=0, got %d", cfg.RedisDB)
	}
	if cfg.RedisPoolSize != 20 {
		t.Errorf("expected REDIS_POOL_SIZE=20, got %d", cfg.RedisPoolSize)
	}
	if cfg.GRPCServerAddr != "localhost:50051" {
		t.Errorf("expected GRPC_SERVER_ADDR=localhost:50051, got %s", cfg.GRPCServerAddr)
	}
	if len(cfg.VoteTopics) != 3 {
		t.Errorf("expected 3 vote topics, got %d", len(cfg.VoteTopics))
	}
	if cfg.VoteTopics[0] != "golang" || cfg.VoteTopics[1] != "kubernetes" || cfg.VoteTopics[2] != "microservices" {
		t.Errorf("unexpected vote topics: %v", cfg.VoteTopics)
	}
	if cfg.IdempotencyTTL != 3600*time.Second {
		t.Errorf("expected IDEMPOTENCY_TTL=3600s, got %v", cfg.IdempotencyTTL)
	}
	if cfg.RateLimitPerSec != 100 {
		t.Errorf("expected RATE_LIMIT_PER_SEC=100, got %d", cfg.RateLimitPerSec)
	}
	if cfg.K8sNamespace != "default" {
		t.Errorf("expected K8S_NAMESPACE=default, got %s", cfg.K8sNamespace)
	}
	if cfg.PodName != "unknown" {
		t.Errorf("expected POD_NAME=unknown, got %s", cfg.PodName)
	}
}

func TestLoadWithEnv(t *testing.T) {
	os.Clearenv()
	os.Setenv("HTTP_SERVER_PORT", "9090")
	os.Setenv("GRPC_SERVER_PORT", "50052")
	os.Setenv("METRICS_PORT", "9091")
	os.Setenv("REDIS_ADDR", "redis-cluster:6379")
	os.Setenv("REDIS_PASSWORD", "secret")
	os.Setenv("REDIS_DB", "1")
	os.Setenv("REDIS_POOL_SIZE", "50")
	os.Setenv("GRPC_SERVER_ADDR", "grpcserver:50051")
	os.Setenv("GRPC_SERVICE_NAME", "grpc-prod")
	os.Setenv("IDEMPOTENCY_TTL_SECONDS", "7200")
	os.Setenv("RATE_LIMIT_PER_SEC", "200")
	os.Setenv("K8S_NAMESPACE", "production")
	os.Setenv("POD_NAME", "httpserver-abc123")

	cfg := Load()

	if cfg.HTTPServerPort != "9090" {
		t.Errorf("expected HTTP_SERVER_PORT=9090, got %s", cfg.HTTPServerPort)
	}
	if cfg.GRPCServerPort != "50052" {
		t.Errorf("expected GRPC_SERVER_PORT=50052, got %s", cfg.GRPCServerPort)
	}
	if cfg.MetricsPort != "9091" {
		t.Errorf("expected METRICS_PORT=9091, got %s", cfg.MetricsPort)
	}
	if cfg.RedisAddr != "redis-cluster:6379" {
		t.Errorf("expected REDIS_ADDR=redis-cluster:6379, got %s", cfg.RedisAddr)
	}
	if cfg.RedisPassword != "secret" {
		t.Errorf("expected REDIS_PASSWORD=secret, got %s", cfg.RedisPassword)
	}
	if cfg.RedisDB != 1 {
		t.Errorf("expected REDIS_DB=1, got %d", cfg.RedisDB)
	}
	if cfg.RedisPoolSize != 50 {
		t.Errorf("expected REDIS_POOL_SIZE=50, got %d", cfg.RedisPoolSize)
	}
	if cfg.GRPCServerAddr != "grpcserver:50051" {
		t.Errorf("expected GRPC_SERVER_ADDR=grpcserver:50051, got %s", cfg.GRPCServerAddr)
	}
	if cfg.GRPCServiceName != "grpc-prod" {
		t.Errorf("expected GRPC_SERVICE_NAME=grpc-prod, got %s", cfg.GRPCServiceName)
	}
	if cfg.IdempotencyTTL != 7200*time.Second {
		t.Errorf("expected IDEMPOTENCY_TTL=7200s, got %v", cfg.IdempotencyTTL)
	}
	if cfg.RateLimitPerSec != 200 {
		t.Errorf("expected RATE_LIMIT_PER_SEC=200, got %d", cfg.RateLimitPerSec)
	}
	if cfg.K8sNamespace != "production" {
		t.Errorf("expected K8S_NAMESPACE=production, got %s", cfg.K8sNamespace)
	}
	if cfg.PodName != "httpserver-abc123" {
		t.Errorf("expected POD_NAME=httpserver-abc123, got %s", cfg.PodName)
	}
}

func TestLoadPartialEnv(t *testing.T) {
	os.Clearenv()
	os.Setenv("HTTP_SERVER_PORT", "3000")
	os.Setenv("REDIS_ADDR", "myredis:6379")

	cfg := Load()

	// Should use env values
	if cfg.HTTPServerPort != "3000" {
		t.Errorf("expected HTTP_SERVER_PORT=3000, got %s", cfg.HTTPServerPort)
	}
	if cfg.RedisAddr != "myredis:6379" {
		t.Errorf("expected REDIS_ADDR=myredis:6379, got %s", cfg.RedisAddr)
	}

	// Should use defaults for unset values
	if cfg.GRPCServerPort != "50051" {
		t.Errorf("expected GRPC_SERVER_PORT=50051 (default), got %s", cfg.GRPCServerPort)
	}
	if cfg.MetricsPort != "9090" {
		t.Errorf("expected METRICS_PORT=9090 (default), got %s", cfg.MetricsPort)
	}
}

func TestGetEnvIntInvalid(t *testing.T) {
	os.Clearenv()
	os.Setenv("REDIS_DB", "not-a-number")

	cfg := Load()

	// Should fall back to default
	if cfg.RedisDB != 0 {
		t.Errorf("expected REDIS_DB=0 (default for invalid value), got %d", cfg.RedisDB)
	}
}
