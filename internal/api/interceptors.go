package api

import (
	"context"
	"log"
	"time"

	"github.com/if-voting-app-main/pkg/metrics"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// UnaryServerInterceptor is a gRPC unary interceptor for metrics and logging
func UnaryServerInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	start := time.Now()

	// Call the handler
	resp, err := handler(ctx, req)

	// Record metrics
	duration := time.Since(start).Seconds()
	statusCode := "ok"
	if err != nil {
		st, ok := status.FromError(err)
		if ok {
			statusCode = st.Code().String()
		} else {
			statusCode = codes.Unknown.String()
		}
	}

	metrics.GRPCRequestDuration.WithLabelValues(info.FullMethod, statusCode).Observe(duration)
	metrics.GRPCRequestsTotal.WithLabelValues(info.FullMethod, statusCode).Inc()

	// Log
	if err != nil {
		log.Printf("[gRPC] %s - %s - %v", info.FullMethod, statusCode, err)
	} else {
		log.Printf("[gRPC] %s - %s - %.3fms", info.FullMethod, statusCode, duration*1000)
	}

	return resp, err
}

// StreamServerInterceptor is a gRPC stream interceptor for metrics
func StreamServerInterceptor(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	start := time.Now()
	err := handler(srv, ss)

	duration := time.Since(start).Seconds()
	statusCode := "ok"
	if err != nil {
		st, ok := status.FromError(err)
		if ok {
			statusCode = st.Code().String()
		} else {
			statusCode = codes.Unknown.String()
		}
	}

	metrics.GRPCRequestDuration.WithLabelValues(info.FullMethod, statusCode).Observe(duration)
	metrics.GRPCRequestsTotal.WithLabelValues(info.FullMethod, statusCode).Inc()

	return err
}
