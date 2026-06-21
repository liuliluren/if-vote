package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/if-voting-app-main/internal/config"
	"github.com/if-voting-app-main/internal/model"
	"github.com/if-voting-app-main/pkg/redisutil"
)

// FallbackHandler handles HTTP requests with direct Redis access (no gRPC)
type FallbackHandler struct {
	cfg      *config.Config
	redisCli *redisutil.RedisClient
}

// NewFallbackHandler creates a new fallback handler
func NewFallbackHandler(cfg *config.Config, redisCli *redisutil.RedisClient) *FallbackHandler {
	return &FallbackHandler{
		cfg:      cfg,
		redisCli: redisCli,
	}
}

// RegisterRoutes registers HTTP routes
func (h *FallbackHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/vote", h.handleVote)
	mux.HandleFunc("/api/results", h.handleGetResults)
	mux.HandleFunc("/api/user/vote", h.handleGetUserVote)
	mux.HandleFunc("/api/topics", h.handleGetTopics)
	mux.HandleFunc("/api/health", h.handleHealth)
	mux.HandleFunc("/api/cancel-vote", h.handleCancelVote)
	mux.HandleFunc("/api/results/stream", h.handleResultsStream)
}

func (h *FallbackHandler) handleVote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	userID := r.Header.Get("X-User-ID")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "X-User-ID header is required")
		return
	}

	var req model.VoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.UserID = userID

	requestID := r.Header.Get("X-Request-ID")
	if requestID == "" {
		requestID = fmt.Sprintf("%s:%d", userID, time.Now().UnixNano())
	}

	timestamp := time.Now().UnixNano()

	ctx := r.Context()
	result, err := h.redisCli.CastVote(ctx, userID, req.TopicID, timestamp, requestID, int(h.cfg.IdempotencyTTL.Seconds()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Vote failed: %v", err))
		return
	}

	if result.Success {
		_ = h.redisCli.PublishResults(ctx, result.Results, result.Version)
	}

	writeJSON(w, http.StatusOK, model.VoteResponse{
		Success: result.Success,
		Message: result.TopicID,
		Results: result.Results,
		Version: result.Version,
	})
}

func (h *FallbackHandler) handleGetResults(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	ctx := r.Context()
	results, version, err := h.redisCli.GetResults(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get results: %v", err))
		return
	}

	totalVotes := int64(0)
	for _, count := range results {
		totalVotes += count
	}

	writeJSON(w, http.StatusOK, model.ResultsResponse{
		Results:    results,
		TotalVotes: totalVotes,
		Version:    version,
	})
}

func (h *FallbackHandler) handleGetUserVote(w http.ResponseWriter, r *http.Request) {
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
	hasVoted, topicID, err := h.redisCli.GetUserVote(ctx, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get user vote: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, model.UserVoteResponse{
		HasVoted: hasVoted,
		TopicID:  topicID,
	})
}

func (h *FallbackHandler) handleGetTopics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	ctx := r.Context()
	results, _, err := h.redisCli.GetResults(ctx)
	if err != nil {
		results = make(map[string]int64)
	}

	topics := make([]model.Topic, 0, len(h.cfg.VoteTopics))
	for _, topicID := range h.cfg.VoteTopics {
		votes := int64(0)
		if results != nil {
			votes = results[topicID]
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

func (h *FallbackHandler) handleCancelVote(w http.ResponseWriter, r *http.Request) {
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

func (h *FallbackHandler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "healthy",
		"service": "httpserver-fallback",
	})
}

// handleResultsStream handles SSE (Server-Sent Events) for real-time result updates
func (h *FallbackHandler) handleResultsStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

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

	// Send initial results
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

	// Subscribe to Redis Pub/Sub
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
