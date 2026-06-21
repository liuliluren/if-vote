package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// HTTPRequestDuration tracks HTTP request durations
	HTTPRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "Duration of HTTP requests in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "path", "status"})

	// HTTPRequestsTotal tracks total HTTP requests
	HTTPRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total number of HTTP requests",
	}, []string{"method", "path", "status"})

	// GRPCRequestDuration tracks gRPC request durations
	GRPCRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "grpc_request_duration_seconds",
		Help:    "Duration of gRPC requests in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "status"})

	// GRPCRequestsTotal tracks total gRPC requests
	GRPCRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "grpc_requests_total",
		Help: "Total number of gRPC requests",
	}, []string{"method", "status"})

	// VotesCast tracks total votes cast
	VotesCast = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "votes_cast_total",
		Help: "Total number of votes cast",
	}, []string{"topic"})

	// VoteErrors tracks vote errors
	VoteErrors = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "vote_errors_total",
		Help: "Total number of vote errors",
	}, []string{"error_type"})

	// ActiveConnections tracks active connections
	ActiveConnections = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "active_connections",
		Help: "Number of active connections",
	})

	// RedisOperationDuration tracks Redis operation durations
	RedisOperationDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "redis_operation_duration_seconds",
		Help:    "Duration of Redis operations in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"operation"})

	// IdempotencyHits tracks idempotency key hits
	IdempotencyHits = promauto.NewCounter(prometheus.CounterOpts{
		Name: "idempotency_hits_total",
		Help: "Total number of idempotency key hits",
	})
)
