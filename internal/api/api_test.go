package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/if-voting-app-main/internal/config"
	"github.com/if-voting-app-main/internal/model"
	pb "github.com/if-voting-app-main/pkg/proto"
	"github.com/if-voting-app-main/pkg/redisutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// setupTestRedis creates a Redis client for testing
func setupTestRedis(t *testing.T) *redisutil.RedisClient {
	cfg := config.Load()
	// Use DB 1 for tests by default (can be overridden via REDIS_DB env var)
	if cfg.RedisDB == 0 {
		cfg.RedisDB = 1
	}
	client, err := redisutil.NewRedisClient(cfg)
	if err != nil {
		t.Skipf("Redis not available: %v", err)
	}
	// Clean up test data
	ctx := context.Background()
	client.FlushDB(ctx)
	return client
}

func TestGetVoteMessage(t *testing.T) {
	tests := []struct {
		success bool
		topicID string
		expect  string
	}{
		{true, "golang", "Successfully voted for golang"},
		{true, "kubernetes", "Successfully voted for kubernetes"},
		{false, "", "Vote already processed"},
		{false, "golang", "Vote already processed"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("success=%v topic=%s", tt.success, tt.topicID), func(t *testing.T) {
			msg := getVoteMessage(tt.success, tt.topicID)
			if msg != tt.expect {
				t.Errorf("getVoteMessage(%v, %q) = %q, want %q", tt.success, tt.topicID, msg, tt.expect)
			}
		})
	}
}

func TestGetTopicDisplayName(t *testing.T) {
	tests := []struct {
		topicID string
		expect  string
	}{
		{"golang", "Go Programming Language"},
		{"kubernetes", "Kubernetes & Cloud Native"},
		{"microservices", "Microservices Architecture"},
		{"unknown", "Unknown"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.topicID, func(t *testing.T) {
			name := getTopicDisplayName(tt.topicID)
			if name != tt.expect {
				t.Errorf("getTopicDisplayName(%q) = %q, want %q", tt.topicID, name, tt.expect)
			}
		})
	}
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	data := map[string]string{"key": "value"}
	writeJSON(rec, http.StatusOK, data)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("expected Content-Type application/json, got %s", rec.Header().Get("Content-Type"))
	}

	var decoded map[string]string
	json.NewDecoder(rec.Body).Decode(&decoded)
	if decoded["key"] != "value" {
		t.Errorf("expected body key=value, got %q", decoded["key"])
	}
}

func TestWriteError(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, http.StatusBadRequest, "invalid request")

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}

	var errResp model.ErrorResponse
	json.NewDecoder(rec.Body).Decode(&errResp)
	if errResp.Error != "Bad Request" {
		t.Errorf("expected Error='Bad Request', got %q", errResp.Error)
	}
	if errResp.Message != "invalid request" {
		t.Errorf("expected Message='invalid request', got %q", errResp.Message)
	}
}

func TestWriteErrorNotFound(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, http.StatusNotFound, "resource not found")

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", rec.Code)
	}

	var errResp model.ErrorResponse
	json.NewDecoder(rec.Body).Decode(&errResp)
	if errResp.Error != "Not Found" {
		t.Errorf("expected Error='Not Found', got %q", errResp.Error)
	}
}

// TestFallbackHandlerVote tests the fallback handler's vote endpoint
func TestFallbackHandlerVote(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	handler := NewFallbackHandler(cfg, redisCli)

	// Initialize topics
	ctx := context.Background()
	redisCli.InitializeTopics(ctx, cfg.VoteTopics)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Test successful vote
	body := `{"topic_id":"golang"}`
	req := httptest.NewRequest(http.MethodPost, "/api/vote", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", "test-user-1")
	req.Header.Set("X-Request-ID", "req-1")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}

	var resp model.VoteResponse
	json.NewDecoder(rec.Body).Decode(&resp)
	if !resp.Success {
		t.Errorf("expected success=true, got %v", resp.Success)
	}
	if resp.Results["golang"] != 1 {
		t.Errorf("expected golang=1, got %d", resp.Results["golang"])
	}
}

func TestFallbackHandlerVoteIdempotency(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	handler := NewFallbackHandler(cfg, redisCli)

	ctx := context.Background()
	redisCli.InitializeTopics(ctx, cfg.VoteTopics)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// First vote
	body := `{"topic_id":"golang"}`
	req := httptest.NewRequest(http.MethodPost, "/api/vote", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", "test-user-2")
	req.Header.Set("X-Request-ID", "req-2")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("first vote: expected 200, got %d", rec.Code)
	}

	// Same request ID - should be idempotent
	req2 := httptest.NewRequest(http.MethodPost, "/api/vote", strings.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-User-ID", "test-user-2")
	req2.Header.Set("X-Request-ID", "req-2")

	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Errorf("idempotent request: expected 200, got %d", rec2.Code)
	}

	var resp model.VoteResponse
	json.NewDecoder(rec2.Body).Decode(&resp)
	if resp.Success {
		t.Errorf("expected success=false for duplicate request, got %v", resp.Success)
	}
}

func TestFallbackHandlerGetResults(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	handler := NewFallbackHandler(cfg, redisCli)

	ctx := context.Background()
	redisCli.InitializeTopics(ctx, cfg.VoteTopics)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Cast some votes first
	redisCli.CastVote(ctx, "user-a", "golang", time.Now().UnixNano(), "req-a", 3600)
	redisCli.CastVote(ctx, "user-b", "kubernetes", time.Now().UnixNano(), "req-b", 3600)
	redisCli.CastVote(ctx, "user-c", "golang", time.Now().UnixNano(), "req-c", 3600)

	// Get results
	req := httptest.NewRequest(http.MethodGet, "/api/results", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var resp model.ResultsResponse
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp.TotalVotes != 3 {
		t.Errorf("expected TotalVotes=3, got %d", resp.TotalVotes)
	}
	if resp.Results["golang"] != 2 {
		t.Errorf("expected golang=2, got %d", resp.Results["golang"])
	}
	if resp.Results["kubernetes"] != 1 {
		t.Errorf("expected kubernetes=1, got %d", resp.Results["kubernetes"])
	}
}

func TestFallbackHandlerGetUserVote(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	handler := NewFallbackHandler(cfg, redisCli)

	ctx := context.Background()
	redisCli.InitializeTopics(ctx, cfg.VoteTopics)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Cast a vote
	redisCli.CastVote(ctx, "user-x", "microservices", time.Now().UnixNano(), "req-x", 3600)

	// Check user vote
	req := httptest.NewRequest(http.MethodGet, "/api/user/vote", nil)
	req.Header.Set("X-User-ID", "user-x")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var resp model.UserVoteResponse
	json.NewDecoder(rec.Body).Decode(&resp)
	if !resp.HasVoted {
		t.Errorf("expected HasVoted=true, got %v", resp.HasVoted)
	}
	if resp.TopicID != "microservices" {
		t.Errorf("expected TopicID=microservices, got %q", resp.TopicID)
	}
}

func TestFallbackHandlerGetUserVoteNotVoted(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	handler := NewFallbackHandler(cfg, redisCli)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/user/vote", nil)
	req.Header.Set("X-User-ID", "user-never-voted")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	var resp model.UserVoteResponse
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp.HasVoted {
		t.Errorf("expected HasVoted=false, got %v", resp.HasVoted)
	}
}

func TestFallbackHandlerGetTopics(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	handler := NewFallbackHandler(cfg, redisCli)

	ctx := context.Background()
	redisCli.InitializeTopics(ctx, cfg.VoteTopics)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/topics", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var resp model.TopicsResponse
	json.NewDecoder(rec.Body).Decode(&resp)
	if len(resp.Topics) != 3 {
		t.Errorf("expected 3 topics, got %d", len(resp.Topics))
	}
}

func TestFallbackHandlerCancelVote(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	handler := NewFallbackHandler(cfg, redisCli)

	ctx := context.Background()
	redisCli.InitializeTopics(ctx, cfg.VoteTopics)

	// Cast a vote first
	redisCli.CastVote(ctx, "user-cancel", "kubernetes", time.Now().UnixNano(), "req-cancel-1", 3600)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Cancel vote
	req := httptest.NewRequest(http.MethodPost, "/api/cancel-vote", nil)
	req.Header.Set("X-User-ID", "user-cancel")
	req.Header.Set("X-Request-ID", "cancel-req-1")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var resp model.VoteResponse
	json.NewDecoder(rec.Body).Decode(&resp)
	if !resp.Success {
		t.Errorf("expected success=true, got %v", resp.Success)
	}
	if resp.Results["kubernetes"] != 0 {
		t.Errorf("expected kubernetes=0 after cancel, got %d", resp.Results["kubernetes"])
	}
}

func TestFallbackHandlerHealth(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	handler := NewFallbackHandler(cfg, redisCli)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var resp map[string]string
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp["status"] != "healthy" {
		t.Errorf("expected status=healthy, got %q", resp["status"])
	}
	if resp["service"] != "httpserver-fallback" {
		t.Errorf("expected service=httpserver-fallback, got %q", resp["service"])
	}
}

func TestFallbackHandlerMissingUserID(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	handler := NewFallbackHandler(cfg, redisCli)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Vote without X-User-ID
	body := `{"topic_id":"golang"}`
	req := httptest.NewRequest(http.MethodPost, "/api/vote", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing user ID, got %d", rec.Code)
	}
}

func TestFallbackHandlerWrongMethod(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	handler := NewFallbackHandler(cfg, redisCli)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Use wrong method
	req := httptest.NewRequest(http.MethodDelete, "/api/vote", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405 for wrong method, got %d", rec.Code)
	}
}

// TestVoteServiceImpl tests the gRPC service implementation
func TestVoteServiceImplValidation(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	svc := NewVoteServiceImpl(redisCli, cfg)

	// Test missing user_id
	_, err := svc.CastVote(context.Background(), &pb.CastVoteRequest{
		UserId:    "",
		TopicId:   "golang",
		Timestamp: time.Now().UnixNano(),
	})
	if err == nil {
		t.Error("expected error for empty user_id")
	}

	// Test missing topic_id
	_, err = svc.CastVote(context.Background(), &pb.CastVoteRequest{
		UserId:    "user1",
		TopicId:   "",
		Timestamp: time.Now().UnixNano(),
	})
	if err == nil {
		t.Error("expected error for empty topic_id")
	}

	// Test invalid topic
	_, err = svc.CastVote(context.Background(), &pb.CastVoteRequest{
		UserId:    "user1",
		TopicId:   "invalid-topic",
		Timestamp: time.Now().UnixNano(),
	})
	if err == nil {
		t.Error("expected error for invalid topic")
	}

	// Test GetUserVote with empty user_id
	_, err = svc.GetUserVote(context.Background(), &pb.GetUserVoteRequest{UserId: ""})
	if err == nil {
		t.Error("expected error for empty user_id in GetUserVote")
	}
}

func TestVoteServiceImplCastAndGetResults(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	svc := NewVoteServiceImpl(redisCli, cfg)

	ctx := context.Background()
	redisCli.InitializeTopics(ctx, cfg.VoteTopics)

	// Cast a vote
	resp, err := svc.CastVote(ctx, &pb.CastVoteRequest{
		UserId:    "grpc-user-1",
		TopicId:   "golang",
		Timestamp: time.Now().UnixNano(),
		RequestId: "grpc-req-1",
	})
	if err != nil {
		t.Fatalf("CastVote failed: %v", err)
	}
	if !resp.Success {
		t.Errorf("expected success=true")
	}

	// Get results
	results, err := svc.GetResults(ctx, &pb.GetResultsRequest{})
	if err != nil {
		t.Fatalf("GetResults failed: %v", err)
	}
	if results.Results["golang"] != 1 {
		t.Errorf("expected golang=1, got %d", results.Results["golang"])
	}
	if results.TotalVotes != 1 {
		t.Errorf("expected TotalVotes=1, got %d", results.TotalVotes)
	}
}

func TestUnaryServerInterceptor(t *testing.T) {
	// Create a simple handler that succeeds
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return "response", nil
	}

	info := &grpc.UnaryServerInfo{
		FullMethod: "/vote.VoteService/CastVote",
	}

	resp, err := UnaryServerInterceptor(context.Background(), "request", info, handler)
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
	if resp != "response" {
		t.Errorf("expected 'response', got %v", resp)
	}
}

func TestUnaryServerInterceptorWithError(t *testing.T) {
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return nil, status.Error(codes.InvalidArgument, "invalid argument")
	}

	info := &grpc.UnaryServerInfo{
		FullMethod: "/vote.VoteService/CastVote",
	}

	_, err := UnaryServerInterceptor(context.Background(), "request", info, handler)
	if err == nil {
		t.Error("expected error, got nil")
	}
	st, ok := status.FromError(err)
	if !ok {
		t.Error("expected gRPC status error")
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", st.Code())
	}
}

func TestStreamServerInterceptor(t *testing.T) {
	handler := func(srv interface{}, ss grpc.ServerStream) error {
		return nil
	}

	info := &grpc.StreamServerInfo{
		FullMethod: "/vote.VoteService/StreamResults",
	}

	err := StreamServerInterceptor(nil, nil, info, handler)
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

func TestStreamServerInterceptorWithError(t *testing.T) {
	handler := func(srv interface{}, ss grpc.ServerStream) error {
		return status.Error(codes.Unavailable, "service unavailable")
	}

	info := &grpc.StreamServerInfo{
		FullMethod: "/vote.VoteService/StreamResults",
	}

	err := StreamServerInterceptor(nil, nil, info, handler)
	if err == nil {
		t.Error("expected error, got nil")
	}
}

func TestVoteServiceImplGetUserVote(t *testing.T) {
	redisCli := setupTestRedis(t)
	defer redisCli.Close()

	cfg := config.Load()
	svc := NewVoteServiceImpl(redisCli, cfg)

	ctx := context.Background()
	redisCli.InitializeTopics(ctx, cfg.VoteTopics)

	// User hasn't voted yet
	userResp, err := svc.GetUserVote(ctx, &pb.GetUserVoteRequest{UserId: "grpc-user-2"})
	if err != nil {
		t.Fatalf("GetUserVote failed: %v", err)
	}
	if userResp.HasVoted {
		t.Errorf("expected HasVoted=false initially")
	}

	// Cast vote
	svc.CastVote(ctx, &pb.CastVoteRequest{
		UserId:    "grpc-user-2",
		TopicId:   "kubernetes",
		Timestamp: time.Now().UnixNano(),
		RequestId: "grpc-req-2",
	})

	// Check again
	userResp, err = svc.GetUserVote(ctx, &pb.GetUserVoteRequest{UserId: "grpc-user-2"})
	if err != nil {
		t.Fatalf("GetUserVote failed: %v", err)
	}
	if !userResp.HasVoted {
		t.Errorf("expected HasVoted=true after voting")
	}
	if userResp.TopicId != "kubernetes" {
		t.Errorf("expected TopicId=kubernetes, got %q", userResp.TopicId)
	}
}
