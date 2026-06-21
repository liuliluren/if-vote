package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/if-voting-app-main/internal/api"
	"github.com/if-voting-app-main/internal/config"
	pb "github.com/if-voting-app-main/pkg/proto"
	"github.com/if-voting-app-main/pkg/redisutil"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("Starting gRPC Server...")

	// Load configuration
	cfg := config.Load()

	// Initialize Redis client
	redisCli, err := redisutil.NewRedisClient(cfg)
	if err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer redisCli.Close()

	// Initialize voting topics in Redis
	ctx := context.Background()
	if err := redisCli.InitializeTopics(ctx, cfg.VoteTopics); err != nil {
		// Topics may already exist, that's fine
		log.Printf("Note: %v", err)
	}

	// Create gRPC server
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(api.UnaryServerInterceptor),
		grpc.StreamInterceptor(api.StreamServerInterceptor),
	)

	// Register VoteService
	voteService := api.NewVoteServiceImpl(redisCli, cfg)
	pb.RegisterVoteServiceServer(grpcServer, voteService)

	// Register health service
	healthServer := health.NewServer()
	healthServer.SetServingStatus("vote.VoteService", grpc_health_v1.HealthCheckResponse_SERVING)
	grpc_health_v1.RegisterHealthServer(grpcServer, healthServer)

	// Register reflection for debugging
	reflection.Register(grpcServer)

	// Start metrics HTTP server in goroutine
	go func() {
		metricsMux := http.NewServeMux()
		metricsMux.Handle("/metrics", promhttp.Handler())
		metricsAddr := fmt.Sprintf(":%s", cfg.MetricsPort)
		log.Printf("Metrics server listening on %s", metricsAddr)
		if err := http.ListenAndServe(metricsAddr, metricsMux); err != nil {
			log.Printf("Metrics server error: %v", err)
		}
	}()

	// Start gRPC server
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", cfg.GRPCServerPort))
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	go func() {
		log.Printf("gRPC Server listening on port %s", cfg.GRPCServerPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("gRPC Server failed: %v", err)
		}
	}()

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down gRPC Server...")
	grpcServer.GracefulStop()
	log.Println("gRPC Server exited")
}
