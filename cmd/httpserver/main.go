package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/if-voting-app-main/internal/api"
	"github.com/if-voting-app-main/internal/config"
	"github.com/if-voting-app-main/internal/middleware"
	"github.com/if-voting-app-main/pkg/redisutil"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("Starting HTTP Server...")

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
		log.Fatalf("Failed to initialize topics: %v", err)
	}

	// Create HTTP handler with gRPC connection
	handler, err := api.NewHTTPHandler(cfg, redisCli)
	if err != nil {
		log.Printf("Warning: Failed to connect to gRPC server: %v", err)
		log.Println("Starting in standalone mode (direct Redis access)...")
		handler = nil
	}
	if handler != nil {
		defer handler.Close()
	}

	// Set up HTTP routes
	mux := http.NewServeMux()

	// Serve static files
	fs := http.FileServer(http.Dir("./web/static"))
	mux.Handle("/static/", http.StripPrefix("/static/", fs))

	// Serve the login page
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./web/templates/login.html")
	})

	// Serve the main page
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.ServeFile(w, r, "./web/templates/index.html")
			return
		}
		fs.ServeHTTP(w, r)
	})

	// Register API routes if handler is available
	if handler != nil {
		handler.RegisterRoutes(mux)
	} else {
		// Register fallback routes using direct Redis access
		registerFallbackRoutes(mux, cfg, redisCli)
	}

	// Metrics endpoint
	mux.Handle("/metrics", promhttp.Handler())

	// Apply middleware
	var httpHandler http.Handler = mux
	httpHandler = middleware.CORSMiddleware(httpHandler)
	httpHandler = middleware.MetricsMiddleware(httpHandler)
	httpHandler = middleware.LoggingMiddleware(httpHandler)

	// Create HTTP server
	// Note: WriteTimeout is set to 0 to support SSE (Server-Sent Events) long-lived connections
	server := &http.Server{
		Addr:              fmt.Sprintf(":%s", cfg.HTTPServerPort),
		Handler:           httpHandler,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      0, // Disabled for SSE long-lived connections
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		log.Printf("HTTP Server listening on port %s", cfg.HTTPServerPort)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP Server failed: %v", err)
		}
	}()

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down HTTP Server...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("HTTP Server forced to shutdown: %v", err)
	}

	log.Println("HTTP Server exited")
}

// registerFallbackRoutes registers routes that use Redis directly (without gRPC)
func registerFallbackRoutes(mux *http.ServeMux, cfg *config.Config, redisCli *redisutil.RedisClient) {
	// Create a simple handler for direct Redis access
	fallbackHandler := api.NewFallbackHandler(cfg, redisCli)
	fallbackHandler.RegisterRoutes(mux)
	log.Println("Running in fallback mode with direct Redis access")
}
