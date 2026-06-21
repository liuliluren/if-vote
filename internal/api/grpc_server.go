package api

import (
	"context"
	"fmt"
	"time"

	"github.com/if-voting-app-main/internal/config"
	"github.com/if-voting-app-main/pkg/metrics"
	pb "github.com/if-voting-app-main/pkg/proto"
	"github.com/if-voting-app-main/pkg/redisutil"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// VoteServiceImpl implements the VoteService gRPC server
type VoteServiceImpl struct {
	pb.UnimplementedVoteServiceServer
	redisClient *redisutil.RedisClient
	cfg         *config.Config
}

// NewVoteServiceImpl creates a new VoteServiceImpl
func NewVoteServiceImpl(redisClient *redisutil.RedisClient, cfg *config.Config) *VoteServiceImpl {
	return &VoteServiceImpl{
		redisClient: redisClient,
		cfg:         cfg,
	}
}

// CastVote handles a vote submission
func (s *VoteServiceImpl) CastVote(ctx context.Context, req *pb.CastVoteRequest) (*pb.CastVoteResponse, error) {
	start := time.Now()
	defer func() {
		metrics.GRPCRequestDuration.WithLabelValues("CastVote", "ok").Observe(time.Since(start).Seconds())
		metrics.GRPCRequestsTotal.WithLabelValues("CastVote", "ok").Inc()
	}()

	// Validate request
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	if req.TopicId == "" {
		return nil, status.Error(codes.InvalidArgument, "topic_id is required")
	}

	// Validate topic
	validTopic := false
	for _, topic := range s.cfg.VoteTopics {
		if topic == req.TopicId {
			validTopic = true
			break
		}
	}
	if !validTopic {
		metrics.VoteErrors.WithLabelValues("invalid_topic").Inc()
		return nil, status.Error(codes.InvalidArgument, fmt.Sprintf("invalid topic: %s", req.TopicId))
	}

	// Use timestamp from request or current time
	timestamp := req.Timestamp
	if timestamp == 0 {
		timestamp = time.Now().UnixNano()
	}

	// Generate request ID for idempotency if not provided
	requestID := req.RequestId
	if requestID == "" {
		requestID = fmt.Sprintf("%s:%d", req.UserId, timestamp)
	}

	// Cast vote atomically using Lua script
	result, err := s.redisClient.CastVote(ctx, req.UserId, req.TopicId, timestamp, requestID, int(s.cfg.IdempotencyTTL.Seconds()))
	if err != nil {
		metrics.VoteErrors.WithLabelValues("redis_error").Inc()
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to cast vote: %v", err))
	}

	// Publish update notification
	if result.Success {
		metrics.VotesCast.WithLabelValues(req.TopicId).Inc()
		_ = s.redisClient.PublishResults(ctx, result.Results, result.Version)
	}

	return &pb.CastVoteResponse{
		Success: result.Success,
		Message: getVoteMessage(result.Success, result.TopicID),
		Results: result.Results,
		Version: result.Version,
	}, nil
}

// GetResults returns current voting results
func (s *VoteServiceImpl) GetResults(ctx context.Context, req *pb.GetResultsRequest) (*pb.GetResultsResponse, error) {
	start := time.Now()
	defer func() {
		metrics.GRPCRequestDuration.WithLabelValues("GetResults", "ok").Observe(time.Since(start).Seconds())
		metrics.GRPCRequestsTotal.WithLabelValues("GetResults", "ok").Inc()
	}()

	results, version, err := s.redisClient.GetResults(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to get results: %v", err))
	}

	totalVotes := int64(0)
	for _, count := range results {
		totalVotes += count
	}

	return &pb.GetResultsResponse{
		Results:    results,
		TotalVotes: totalVotes,
		Version:    version,
	}, nil
}

// GetUserVote returns a user's current vote status
func (s *VoteServiceImpl) GetUserVote(ctx context.Context, req *pb.GetUserVoteRequest) (*pb.GetUserVoteResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}

	hasVoted, topicID, err := s.redisClient.GetUserVote(ctx, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to get user vote: %v", err))
	}

	_, version, err := s.redisClient.GetResults(ctx)
	if err != nil {
		version = 0
	}

	return &pb.GetUserVoteResponse{
		HasVoted: hasVoted,
		TopicId:  topicID,
		Version:  version,
	}, nil
}

// StreamResults streams voting results to connected clients
func (s *VoteServiceImpl) StreamResults(req *pb.StreamResultsRequest, stream pb.VoteService_StreamResultsServer) error {
	metrics.ActiveConnections.Inc()
	defer metrics.ActiveConnections.Dec()

	ctx := stream.Context()
	pubsub := s.redisClient.SubscribeResults(ctx)
	defer pubsub.Close()

	// Send initial results
	results, version, err := s.redisClient.GetResults(ctx)
	if err == nil {
		totalVotes := int64(0)
		for _, count := range results {
			totalVotes += count
		}
		_ = stream.Send(&pb.StreamResultsResponse{
			Results:    results,
			TotalVotes: totalVotes,
			Version:    version,
		})
	}

	// Listen for updates
	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case _, ok := <-ch:
			if !ok {
				return nil
			}
			// Send updated results
			results, version, err := s.redisClient.GetResults(ctx)
			if err != nil {
				continue
			}
			totalVotes := int64(0)
			for _, count := range results {
				totalVotes += count
			}
			_ = stream.Send(&pb.StreamResultsResponse{
				Results:    results,
				TotalVotes: totalVotes,
				Version:    version,
			})
		}
	}
}

func getVoteMessage(success bool, topicID string) string {
	if !success {
		return "Vote already processed"
	}
	return fmt.Sprintf("Successfully voted for %s", topicID)
}
