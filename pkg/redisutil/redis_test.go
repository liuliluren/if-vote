package redisutil

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/if-voting-app-main/internal/config"
)

func setupTestRedis(t *testing.T) *RedisClient {
	t.Helper()
	cfg := config.Load()
	// Use DB 1 for tests by default (can be overridden via REDIS_DB env var)
	if cfg.RedisDB == 0 {
		cfg.RedisDB = 1
	}
	cfg.RedisPoolSize = 5
	cfg.VoteTopics = []string{"golang", "kubernetes", "microservices"}

	client, err := NewRedisClient(cfg)
	if err != nil {
		t.Skipf("Redis not available: %v", err)
	}

	ctx := context.Background()
	keys := NewVoteKeys()
	client.client.Del(ctx, keys.UserVotes, keys.Results, keys.ProcessedRequests, keys.VersionKey)
	client.InitializeTopics(ctx, cfg.VoteTopics)

	return client
}

func cleanupTestRedis(t *testing.T, client *RedisClient) {
	t.Helper()
	ctx := context.Background()
	keys := NewVoteKeys()
	client.client.Del(ctx, keys.UserVotes, keys.Results, keys.ProcessedRequests, keys.VersionKey)
}

func TestCastVote(t *testing.T) {
	client := setupTestRedis(t)
	defer cleanupTestRedis(t, client)
	defer client.Close()

	ctx := context.Background()

	result, err := client.CastVote(ctx, "user1", "golang", time.Now().UnixNano(), "req1", 3600)
	if err != nil {
		t.Fatalf("Failed to cast vote: %v", err)
	}

	if !result.Success {
		t.Error("Expected vote to succeed")
	}
	if result.TopicID != "golang" {
		t.Errorf("Expected topic 'golang', got '%s'", result.TopicID)
	}
	if result.Results["golang"] != 1 {
		t.Errorf("Expected golang count to be 1, got %d", result.Results["golang"])
	}
	if result.Version <= 0 {
		t.Errorf("Expected version > 0, got %d", result.Version)
	}
}

func TestCastVoteIdempotency(t *testing.T) {
	client := setupTestRedis(t)
	defer cleanupTestRedis(t, client)
	defer client.Close()

	ctx := context.Background()

	result1, err := client.CastVote(ctx, "user2", "kubernetes", time.Now().UnixNano(), "req-dup", 3600)
	if err != nil {
		t.Fatalf("Failed to cast vote: %v", err)
	}
	if !result1.Success {
		t.Error("Expected first vote to succeed")
	}

	result2, err := client.CastVote(ctx, "user2", "kubernetes", time.Now().UnixNano(), "req-dup", 3600)
	if err != nil {
		t.Fatalf("Failed to cast duplicate vote: %v", err)
	}
	if result2.Success {
		t.Error("Expected duplicate vote to be rejected")
	}

	results, _, err := client.GetResults(ctx)
	if err != nil {
		t.Fatalf("Failed to get results: %v", err)
	}
	if results["kubernetes"] != 1 {
		t.Errorf("Expected kubernetes count to be 1, got %d", results["kubernetes"])
	}
}

func TestChangeVote(t *testing.T) {
	client := setupTestRedis(t)
	defer cleanupTestRedis(t, client)
	defer client.Close()

	ctx := context.Background()

	_, err := client.CastVote(ctx, "user3", "golang", time.Now().UnixNano(), "req-change-1", 3600)
	if err != nil {
		t.Fatalf("Failed to cast vote: %v", err)
	}

	result, err := client.CastVote(ctx, "user3", "kubernetes", time.Now().UnixNano(), "req-change-2", 3600)
	if err != nil {
		t.Fatalf("Failed to change vote: %v", err)
	}

	if !result.Success {
		t.Error("Expected vote change to succeed")
	}
	if result.Results["golang"] != 0 {
		t.Errorf("Expected golang count to be 0, got %d", result.Results["golang"])
	}
	if result.Results["kubernetes"] != 1 {
		t.Errorf("Expected kubernetes count to be 1, got %d", result.Results["kubernetes"])
	}
}

func TestCancelVote(t *testing.T) {
	client := setupTestRedis(t)
	defer cleanupTestRedis(t, client)
	defer client.Close()

	ctx := context.Background()

	_, err := client.CastVote(ctx, "user4", "microservices", time.Now().UnixNano(), "req-cancel-1", 3600)
	if err != nil {
		t.Fatalf("Failed to cast vote: %v", err)
	}

	result, err := client.CancelVote(ctx, "user4", "req-cancel-2", 3600)
	if err != nil {
		t.Fatalf("Failed to cancel vote: %v", err)
	}

	if !result.Success {
		t.Error("Expected cancel to succeed")
	}
	if result.Results["microservices"] != 0 {
		t.Errorf("Expected microservices count to be 0, got %d", result.Results["microservices"])
	}

	hasVoted, _, err := client.GetUserVote(ctx, "user4")
	if err != nil {
		t.Fatalf("Failed to get user vote: %v", err)
	}
	if hasVoted {
		t.Error("Expected user to have no vote after cancellation")
	}
}

func TestConcurrentVotes(t *testing.T) {
	client := setupTestRedis(t)
	defer cleanupTestRedis(t, client)
	defer client.Close()

	ctx := context.Background()
	numUsers := 100

	errChan := make(chan error, numUsers)
	for i := 0; i < numUsers; i++ {
		go func(id int) {
			userID := fmt.Sprintf("concurrent-user-%d", id)
			reqID := fmt.Sprintf("concurrent-req-%d", id)
			_, err := client.CastVote(ctx, userID, "golang", time.Now().UnixNano(), reqID, 3600)
			errChan <- err
		}(i)
	}

	for i := 0; i < numUsers; i++ {
		if err := <-errChan; err != nil {
			t.Errorf("Concurrent vote failed: %v", err)
		}
	}

	results, _, err := client.GetResults(ctx)
	if err != nil {
		t.Fatalf("Failed to get results: %v", err)
	}

	if results["golang"] != int64(numUsers) {
		t.Errorf("Expected %d votes for golang, got %d", numUsers, results["golang"])
	}
}

func TestGetResults(t *testing.T) {
	client := setupTestRedis(t)
	defer cleanupTestRedis(t, client)
	defer client.Close()

	ctx := context.Background()

	client.CastVote(ctx, "user5", "golang", time.Now().UnixNano(), "req-res-1", 3600)
	client.CastVote(ctx, "user6", "kubernetes", time.Now().UnixNano(), "req-res-2", 3600)
	client.CastVote(ctx, "user7", "microservices", time.Now().UnixNano(), "req-res-3", 3600)

	results, version, err := client.GetResults(ctx)
	if err != nil {
		t.Fatalf("Failed to get results: %v", err)
	}

	if len(results) != 3 {
		t.Errorf("Expected 3 topics, got %d", len(results))
	}
	if results["golang"] != 1 || results["kubernetes"] != 1 || results["microservices"] != 1 {
		t.Errorf("Expected each topic to have 1 vote, got %v", results)
	}
	if version <= 0 {
		t.Errorf("Expected version > 0, got %d", version)
	}
}

func TestGetUserVote(t *testing.T) {
	client := setupTestRedis(t)
	defer cleanupTestRedis(t, client)
	defer client.Close()

	ctx := context.Background()

	hasVoted, topic, err := client.GetUserVote(ctx, "user8")
	if err != nil {
		t.Fatalf("Failed to get user vote: %v", err)
	}
	if hasVoted {
		t.Error("Expected user to not have voted")
	}
	if topic != "" {
		t.Errorf("Expected empty topic, got '%s'", topic)
	}

	client.CastVote(ctx, "user8", "golang", time.Now().UnixNano(), "req-user-1", 3600)

	hasVoted, topic, err = client.GetUserVote(ctx, "user8")
	if err != nil {
		t.Fatalf("Failed to get user vote: %v", err)
	}
	if !hasVoted {
		t.Error("Expected user to have voted")
	}
	if topic != "golang" {
		t.Errorf("Expected topic 'golang', got '%s'", topic)
	}
}

func TestInitializeTopics(t *testing.T) {
	client := setupTestRedis(t)
	defer cleanupTestRedis(t, client)
	defer client.Close()

	ctx := context.Background()

	results, _, err := client.GetResults(ctx)
	if err != nil {
		t.Fatalf("Failed to get results: %v", err)
	}

	expectedTopics := []string{"golang", "kubernetes", "microservices"}
	for _, topic := range expectedTopics {
		if _, ok := results[topic]; !ok {
			t.Errorf("Expected topic '%s' to exist", topic)
		}
	}
}

func TestCancelNonExistentVote(t *testing.T) {
	client := setupTestRedis(t)
	defer cleanupTestRedis(t, client)
	defer client.Close()

	ctx := context.Background()

	result, err := client.CancelVote(ctx, "user-nonexistent", "req-nonexist", 3600)
	if err != nil {
		t.Fatalf("Failed to cancel non-existent vote: %v", err)
	}

	if result.Success {
		t.Error("Expected cancel to fail for non-existent vote")
	}
}

func TestVersionIncrement(t *testing.T) {
	client := setupTestRedis(t)
	defer cleanupTestRedis(t, client)
	defer client.Close()

	ctx := context.Background()

	var lastVersion int64
	for i := 0; i < 5; i++ {
		userID := fmt.Sprintf("version-user-%d", i)
		reqID := fmt.Sprintf("version-req-%d", i)
		result, err := client.CastVote(ctx, userID, "golang", time.Now().UnixNano(), reqID, 3600)
		if err != nil {
			t.Fatalf("Failed to cast vote: %v", err)
		}

		if result.Version <= lastVersion {
			t.Errorf("Expected version to increase, got %d <= %d", result.Version, lastVersion)
		}
		lastVersion = result.Version
	}
}
