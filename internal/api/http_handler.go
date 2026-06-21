package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/if-voting-app-main/internal/config"
	"github.com/if-voting-app-main/internal/model"
	pb "github.com/if-voting-app-main/pkg/proto"
	"github.com/if-voting-app-main/pkg/redisutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// HTTPHandler handles HTTP requests and forwards to gRPC
type HTTPHandler struct {
	grpcConn   *grpc.ClientConn
	grpcClient pb.VoteServiceClient
	cfg        *config.Config
	redisCli   *redisutil.RedisClient
}

// NewHTTPHandler creates a new HTTP handler
func NewHTTPHandler(cfg *config.Config, redisCli *redisutil.RedisClient) (*HTTPHandler, error) {
	// Set up gRPC connection with client-side load balancing
	// Use GRPC_SERVER_ADDR directly (e.g., "localhost:50051" for local, "grpcserver:50051" for Docker Compose)
	// In Kubernetes, set GRPC_SERVER_ADDR to "dns:///grpcserver:50051" for client-side load balancing
	grpcAddr := cfg.GRPCServerAddr

	// Use context with timeout for gRPC connection
	dialCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(
		dialCtx,
		grpcAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(`{"loadBalancingPolicy":"round_robin"}`),
		grpc.WithBlock(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to gRPC server: %w", err)
	}

	client := pb.NewVoteServiceClient(conn)

	return &HTTPHandler{
		grpcConn:   conn,
		grpcClient: client,
		cfg:        cfg,
		redisCli:   redisCli,
	}, nil
}

// Close closes the gRPC connection
func (h *HTTPHandler) Close() error {
	return h.grpcConn.Close()
}

// RegisterRoutes registers HTTP routes
func (h *HTTPHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/vote", h.handleVote)
	mux.HandleFunc("/api/results", h.handleGetResults)
	mux.HandleFunc("/api/user/vote", h.handleGetUserVote)
	mux.HandleFunc("/api/topics", h.handleGetTopics)
	mux.HandleFunc("/api/health", h.handleHealth)
	mux.HandleFunc("/api/cancel-vote", h.handleCancelVote)
	mux.HandleFunc("/api/results/stream", h.handleResultsStream)
}

// handleVote handles vote submission
func (h *HTTPHandler) handleVote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Extract user ID from header
	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "X-User-ID header is required")
		return
	}

	// Parse request body
	var req model.VoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.UserID = userID

	// Support both "topic" and "topic_id" field names
	if req.TopicID == "" && req.Topic != "" {
		req.TopicID = req.Topic
	}

	// Get request ID from header or generate one
	requestID := r.Header.Get("X-Request-ID")
	if requestID == "" {
		requestID = fmt.Sprintf("%s:%d", userID, time.Now().UnixNano())
	}

	// Get timestamp from header or use current time
	timestampStr := r.Header.Get("X-Timestamp")
	var timestamp int64
	if timestampStr != "" {
		fmt.Sscanf(timestampStr, "%d", &timestamp)
	}
	if timestamp == 0 {
		timestamp = time.Now().UnixNano()
	}

	// Call gRPC server
	ctx := r.Context()
	resp, err := h.grpcClient.CastVote(ctx, &pb.CastVoteRequest{
		UserId:    userID,
		TopicId:   req.TopicID,
		Timestamp: timestamp,
		RequestId: requestID,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Vote failed: %v", err))
		return
	}

	// Set version header
	w.Header().Set("X-Version", fmt.Sprintf("%d", resp.Version))

	writeJSON(w, http.StatusOK, model.VoteResponse{
		Success: resp.Success,
		Message: resp.Message,
		Results: resp.Results,
		Version: resp.Version,
	})
}

// handleGetResults returns current voting results
func (h *HTTPHandler) handleGetResults(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	ctx := r.Context()
	resp, err := h.grpcClient.GetResults(ctx, &pb.GetResultsRequest{})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get results: %v", err))
		return
	}

	w.Header().Set("X-Version", fmt.Sprintf("%d", resp.Version))

	writeJSON(w, http.StatusOK, model.ResultsResponse{
		Results:    resp.Results,
		TotalVotes: resp.TotalVotes,
		Version:    resp.Version,
	})
}

// handleGetUserVote returns a user's current vote
func (h *HTTPHandler) handleGetUserVote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "X-User-ID header is required")
		return
	}

	ctx := r.Context()
	resp, err := h.grpcClient.GetUserVote(ctx, &pb.GetUserVoteRequest{
		UserId: userID,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get user vote: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, model.UserVoteResponse{
		HasVoted: resp.HasVoted,
		TopicID:  resp.TopicId,
		Version:  resp.Version,
	})
}

// handleGetTopics returns available voting topics
func (h *HTTPHandler) handleGetTopics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Get current results to include vote counts
	ctx := r.Context()
	resp, err := h.grpcClient.GetResults(ctx, &pb.GetResultsRequest{})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get results: %v", err))
		return
	}

	topics := make([]model.Topic, 0, len(h.cfg.VoteTopics))
	for _, topicID := range h.cfg.VoteTopics {
		votes := int64(0)
		if resp.Results != nil {
			votes = resp.Results[topicID]
		}
		topics = append(topics, model.Topic{
			ID:    topicID,
			Name:  getTopicDisplayName(topicID),
			Votes: votes,
		})
	}

	writeJSON(w, http.StatusOK, model.TopicsResponse{
		Topics: topics,
	})
}

// handleCancelVote cancels a user's vote
func (h *HTTPHandler) handleCancelVote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "X-User-ID header is required")
		return
	}

	requestID := r.Header.Get("X-Request-ID")
	if requestID == "" {
		requestID = fmt.Sprintf("cancel:%s:%d", userID, time.Now().UnixNano())
	}

	ctx := r.Context()
	result, err := h.redisCli.CancelVote(ctx, userID, requestID, int(h.cfg.IdempotencyTTL.Seconds()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to cancel vote: %v", err))
		return
	}

	if result.Success {
		_ = h.redisCli.PublishResults(ctx, result.Results, result.Version)
	}

	writeJSON(w, http.StatusOK, model.VoteResponse{
		Success: result.Success,
		Message: "Vote cancelled successfully",
		Results: result.Results,
		Version: result.Version,
	})
}

// handleHealth returns health status
func (h *HTTPHandler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "healthy",
		"service": "httpserver",
	})
}

// writeJSON writes a JSON response
func writeJSON(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(data)
}

// writeError writes an error response
func writeError(w http.ResponseWriter, statusCode int, message string) {
	writeJSON(w, statusCode, model.ErrorResponse{
		Error:   http.StatusText(statusCode),
		Message: message,
	})
}

// getTopicDisplayName returns a display name for a topic ID
func getTopicDisplayName(topicID string) string {
	names := map[string]string{
		"golang":        "Go Programming Language",
		"kubernetes":    "Kubernetes & Cloud Native",
		"microservices": "Microservices Architecture",
	}
	if name, ok := names[topicID]; ok {
		return name
	}
	return strings.Title(topicID)
}

// handleResultsStream handles SSE (Server-Sent Events) for real-time result updates
// HTTPServer subscribes to Redis Pub/Sub and pushes updates to all connected browsers
func (h *HTTPHandler) handleResultsStream(w http.ResponseWriter, r *http.Request) {
	// Check that the request is a GET
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}

	ctx := r.Context()

	// Send initial results immediately
	initialResults, initialVersion, err := h.redisCli.GetResults(ctx)
	if err == nil {
		totalVotes := int64(0)
		for _, count := range initialResults {
			totalVotes += count
		}
		initialData, _ := json.Marshal(map[string]interface{}{
			"results":     initialResults,
			"total_votes": totalVotes,
			"version":     initialVersion,
		})
		fmt.Fprintf(w, "data: %s\n\n", initialData)
		flusher.Flush()
	}

	// Subscribe to Redis Pub/Sub for result updates
	pubsub := h.redisCli.SubscribeResults(ctx)
	defer pubsub.Close()

	ch := pubsub.Channel()

	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ch:
			if !ok {
				return
			}
			// Fetch latest results from Redis and push via SSE
			results, version, err := h.redisCli.GetResults(ctx)
			if err != nil {
				continue
			}
			totalVotes := int64(0)
			for _, count := range results {
				totalVotes += count
			}
			data, _ := json.Marshal(map[string]interface{}{
				"results":     results,
				"total_votes": totalVotes,
				"version":     version,
			})
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	}
}
