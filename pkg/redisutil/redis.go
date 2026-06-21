package redisutil

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/if-voting-app-main/internal/config"
)

// fmt is used for error formatting throughout this file

// RedisClient wraps the Redis client with voting-specific operations
type RedisClient struct {
	client *redis.Client
	mu     sync.RWMutex
	// Lua scripts loaded at initialization
	castVoteScript   *redis.Script
	cancelVoteScript *redis.Script
	getResultsScript *redis.Script
}

// VoteKeys holds all Redis key patterns
type VoteKeys struct {
	// Hash: user_id -> {topic_id, version, timestamp}
	UserVotes string
	// Hash: topic_id -> count
	Results string
	// Set: processed request IDs for idempotency
	ProcessedRequests string
	// String: current version number
	VersionKey string
	// PubSub channel for real-time updates
	ResultsChannel string
}

func NewVoteKeys() *VoteKeys {
	return &VoteKeys{
		UserVotes:         "vote:users",
		Results:           "vote:results",
		ProcessedRequests: "vote:processed",
		VersionKey:        "vote:version",
		ResultsChannel:    "vote:results:channel",
	}
}

// Lua script for atomic vote casting with idempotency and version control
const castVoteLuaScript = `
-- KEYS[1]: user_votes hash key
-- KEYS[2]: results hash key
-- KEYS[3]: processed_requests set key
-- KEYS[4]: version key
-- ARGV[1]: user_id
-- ARGV[2]: topic_id
-- ARGV[3]: timestamp
-- ARGV[4]: request_id
-- ARGV[5]: idempotency_ttl_seconds

-- Helper function to get version (default to "0" if nil)
local function getVersion()
    local v = redis.call("GET", KEYS[4])
    if v == false then return "0" end
    return v
end

-- Check idempotency: if request already processed, return current state
local processed = redis.call("SISMEMBER", KEYS[3], ARGV[4])
if processed == 1 then
    local currentVote = redis.call("HGET", KEYS[1], ARGV[1])
    local results = redis.call("HGETALL", KEYS[2])
    local version = getVersion()
    if currentVote == false then currentVote = "" end
    return {0, currentVote, results, version}
end

-- Get user's current vote
local currentVote = redis.call("HGET", KEYS[1], ARGV[1])
local currentTopic = ""
if currentVote and currentVote ~= false then
    currentTopic = currentVote
end

-- If user already voted for this topic, no change needed
if currentTopic == ARGV[2] then
    -- Mark as processed anyway
    redis.call("SADD", KEYS[3], ARGV[4])
    redis.call("EXPIRE", KEYS[3], ARGV[5])
    local results = redis.call("HGETALL", KEYS[2])
    local version = getVersion()
    return {1, currentTopic, results, version}
end


-- If user had a previous vote, decrement that topic
if currentTopic ~= "" then
    redis.call("HINCRBY", KEYS[2], currentTopic, -1)
end

-- Set new vote
redis.call("HSET", KEYS[1], ARGV[1], ARGV[2])

-- Increment new topic
redis.call("HINCRBY", KEYS[2], ARGV[2], 1)

-- Increment version
local newVersion = redis.call("INCR", KEYS[4])

-- Mark request as processed
redis.call("SADD", KEYS[3], ARGV[4])
redis.call("EXPIRE", KEYS[3], ARGV[5])

-- Get all results
local results = redis.call("HGETALL", KEYS[2])

return {1, ARGV[2], results, newVersion}
`

// Lua script for atomic vote cancellation
const cancelVoteLuaScript = `
-- KEYS[1]: user_votes hash key
-- KEYS[2]: results hash key
-- KEYS[3]: processed_requests set key
-- KEYS[4]: version key
-- ARGV[1]: user_id
-- ARGV[2]: request_id
-- ARGV[3]: idempotency_ttl_seconds

-- Helper function to get version (default to "0" if nil)
local function getVersion()
    local v = redis.call("GET", KEYS[4])
    if v == false then return "0" end
    return v
end

-- Check idempotency
local processed = redis.call("SISMEMBER", KEYS[3], ARGV[2])
if processed == 1 then
    local results = redis.call("HGETALL", KEYS[2])
    local version = getVersion()
    return {0, "", results, version}
end

-- Get user's current vote
local currentVote = redis.call("HGET", KEYS[1], ARGV[1])
if currentVote == false then
    -- No vote to cancel
    redis.call("SADD", KEYS[3], ARGV[2])
    redis.call("EXPIRE", KEYS[3], ARGV[3])
    local results = redis.call("HGETALL", KEYS[2])
    local version = getVersion()
    return {0, "", results, version}
end


-- Remove user's vote
redis.call("HDEL", KEYS[1], ARGV[1])

-- Decrement the topic count
redis.call("HINCRBY", KEYS[2], currentVote, -1)

-- Increment version
local newVersion = redis.call("INCR", KEYS[4])

-- Mark request as processed
redis.call("SADD", KEYS[3], ARGV[2])
redis.call("EXPIRE", KEYS[3], ARGV[3])

-- Get all results
local results = redis.call("HGETALL", KEYS[2])

return {1, currentVote, results, newVersion}
`

// Lua script for getting results atomically
const getResultsLuaScript = `
-- KEYS[1]: results hash key
-- KEYS[2]: version key
local results = redis.call("HGETALL", KEYS[1])
local v = redis.call("GET", KEYS[2])
if v == false then v = "0" end
return {results, v}
`

// NewRedisClient creates a new Redis client
func NewRedisClient(cfg *config.Config) (*RedisClient, error) {
	client := redis.NewClient(&redis.Options{
		Addr:         cfg.RedisAddr,
		Password:     cfg.RedisPassword,
		DB:           cfg.RedisDB,
		PoolSize:     cfg.RedisPoolSize,
		MinIdleConns: 5,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolTimeout:  4 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to redis: %w", err)
	}

	rc := &RedisClient{
		client: client,
	}

	// Load Lua scripts
	rc.castVoteScript = redis.NewScript(castVoteLuaScript)
	rc.cancelVoteScript = redis.NewScript(cancelVoteLuaScript)
	rc.getResultsScript = redis.NewScript(getResultsLuaScript)

	return rc, nil
}

// Close closes the Redis connection
func (rc *RedisClient) Close() error {
	return rc.client.Close()
}

// FlushDB clears all data in the current Redis database
// Used primarily for testing to ensure a clean state
func (rc *RedisClient) FlushDB(ctx context.Context) error {
	return rc.client.FlushDB(ctx).Err()
}

// CastVoteResult holds the result of a vote operation
type CastVoteResult struct {
	Success bool
	TopicID string
	Results map[string]int64
	Version int64
}

// CastVote atomically casts a vote using Lua script
func (rc *RedisClient) CastVote(ctx context.Context, userID, topicID string, timestamp int64, requestID string, idempotencyTTL int) (*CastVoteResult, error) {
	keys := NewVoteKeys()

	result, err := rc.castVoteScript.Run(ctx, rc.client, []string{
		keys.UserVotes,
		keys.Results,
		keys.ProcessedRequests,
		keys.VersionKey,
	}, userID, topicID, timestamp, requestID, idempotencyTTL).Result()

	if err != nil {
		return nil, fmt.Errorf("failed to execute cast vote script: %w", err)
	}

	return parseCastVoteResult(result)
}

// CancelVote atomically cancels a user's vote
func (rc *RedisClient) CancelVote(ctx context.Context, userID, requestID string, idempotencyTTL int) (*CastVoteResult, error) {
	keys := NewVoteKeys()

	result, err := rc.cancelVoteScript.Run(ctx, rc.client, []string{
		keys.UserVotes,
		keys.Results,
		keys.ProcessedRequests,
		keys.VersionKey,
	}, userID, requestID, idempotencyTTL).Result()

	if err != nil {
		return nil, fmt.Errorf("failed to execute cancel vote script: %w", err)
	}

	return parseCastVoteResult(result)
}

// GetResults atomically gets current voting results
func (rc *RedisClient) GetResults(ctx context.Context) (map[string]int64, int64, error) {
	keys := NewVoteKeys()

	result, err := rc.getResultsScript.Run(ctx, rc.client, []string{
		keys.Results,
		keys.VersionKey,
	}).Result()

	if err != nil {
		return nil, 0, fmt.Errorf("failed to execute get results script: %w", err)
	}

	return parseGetResultsResult(result)
}

// GetUserVote gets a user's current vote
func (rc *RedisClient) GetUserVote(ctx context.Context, userID string) (bool, string, error) {
	keys := NewVoteKeys()

	vote, err := rc.client.HGet(ctx, keys.UserVotes, userID).Result()
	if err == redis.Nil {
		return false, "", nil
	}
	if err != nil {
		return false, "", fmt.Errorf("failed to get user vote: %w", err)
	}

	return true, vote, nil
}

// PublishResults publishes results to the PubSub channel
func (rc *RedisClient) PublishResults(ctx context.Context, results map[string]int64, version int64) error {
	// We use a simpler approach: just publish a notification
	// The actual results are fetched from Redis when clients receive the notification
	return rc.client.Publish(ctx, NewVoteKeys().ResultsChannel, fmt.Sprintf("%d", version)).Err()
}

// SubscribeResults subscribes to result updates
func (rc *RedisClient) SubscribeResults(ctx context.Context) *redis.PubSub {
	return rc.client.Subscribe(ctx, NewVoteKeys().ResultsChannel)
}

// InitializeTopics initializes the voting topics in Redis if they don't exist
func (rc *RedisClient) InitializeTopics(ctx context.Context, topics []string) error {
	keys := NewVoteKeys()
	for _, topic := range topics {
		exists, err := rc.client.HExists(ctx, keys.Results, topic).Result()
		if err != nil {
			return fmt.Errorf("failed to check topic existence: %w", err)
		}
		if !exists {
			_, err = rc.client.HSet(ctx, keys.Results, topic, 0).Result()
			if err != nil {
				return fmt.Errorf("failed to initialize topic: %w", err)
			}
		}

	}
	return nil
}

// Helper functions to parse Lua script results
func parseCastVoteResult(result interface{}) (*CastVoteResult, error) {
	results, ok := result.([]interface{})
	if !ok || len(results) < 4 {
		return nil, fmt.Errorf("unexpected result format from Lua script")
	}

	success, ok := results[0].(int64)
	if !ok {
		return nil, fmt.Errorf("unexpected success format")
	}

	topicID, _ := results[1].(string)

	rawResults, ok := results[2].([]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected results format")
	}

	parsedResults := make(map[string]int64)
	for i := 0; i < len(rawResults); i += 2 {
		key, ok := rawResults[i].(string)
		if !ok {
			continue
		}
		val, ok := rawResults[i+1].(string)
		if !ok {
			continue
		}
		parsedResults[key] = parseInt64(val)
	}

	var version int64
	switch v := results[3].(type) {
	case int64:
		version = v
	case string:
		version = parseInt64(v)
	}

	return &CastVoteResult{
		Success: success == 1,
		TopicID: topicID,
		Results: parsedResults,
		Version: version,
	}, nil
}

func parseGetResultsResult(result interface{}) (map[string]int64, int64, error) {
	results, ok := result.([]interface{})
	if !ok || len(results) < 2 {
		return nil, 0, fmt.Errorf("unexpected result format from Lua script")
	}

	rawResults, ok := results[0].([]interface{})
	if !ok {
		return nil, 0, fmt.Errorf("unexpected results format")
	}

	parsedResults := make(map[string]int64)
	for i := 0; i < len(rawResults); i += 2 {
		key, ok := rawResults[i].(string)
		if !ok {
			continue
		}
		val, ok := rawResults[i+1].(string)
		if !ok {
			continue
		}
		parsedResults[key] = parseInt64(val)
	}

	var version int64
	switch v := results[1].(type) {
	case int64:
		version = v
	case string:
		version = parseInt64(v)
	}

	return parsedResults, version, nil
}

func parseInt64(s string) int64 {
	var val int64
	fmt.Sscanf(s, "%d", &val)
	return val
}
