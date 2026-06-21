package model

import (
	"encoding/json"
	"testing"
)

func TestVoteRequestJSON(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected VoteRequest
	}{
		{
			name:     "with topic_id",
			input:    `{"user_id":"user1","topic_id":"golang"}`,
			expected: VoteRequest{UserID: "user1", TopicID: "golang"},
		},
		{
			name:     "with topic field",
			input:    `{"user_id":"user1","topic":"kubernetes"}`,
			expected: VoteRequest{UserID: "user1", Topic: "kubernetes"},
		},
		{
			name:     "empty fields",
			input:    `{}`,
			expected: VoteRequest{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req VoteRequest
			if err := json.Unmarshal([]byte(tt.input), &req); err != nil {
				t.Fatalf("failed to unmarshal: %v", err)
			}
			if req.UserID != tt.expected.UserID {
				t.Errorf("expected UserID=%q, got %q", tt.expected.UserID, req.UserID)
			}
			if req.TopicID != tt.expected.TopicID {
				t.Errorf("expected TopicID=%q, got %q", tt.expected.TopicID, req.TopicID)
			}
			if req.Topic != tt.expected.Topic {
				t.Errorf("expected Topic=%q, got %q", tt.expected.Topic, req.Topic)
			}
		})
	}
}

func TestVoteResponseJSON(t *testing.T) {
	resp := VoteResponse{
		Success: true,
		Message: "Vote recorded",
		Results: map[string]int64{"golang": 5, "kubernetes": 3},
		Version: 10,
	}

	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var decoded VoteResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if decoded.Success != true {
		t.Errorf("expected Success=true, got %v", decoded.Success)
	}
	if decoded.Message != "Vote recorded" {
		t.Errorf("expected Message='Vote recorded', got %q", decoded.Message)
	}
	if decoded.Version != 10 {
		t.Errorf("expected Version=10, got %d", decoded.Version)
	}
	if len(decoded.Results) != 2 {
		t.Errorf("expected 2 results, got %d", len(decoded.Results))
	}
	if decoded.Results["golang"] != 5 {
		t.Errorf("expected golang=5, got %d", decoded.Results["golang"])
	}
	if decoded.Results["kubernetes"] != 3 {
		t.Errorf("expected kubernetes=3, got %d", decoded.Results["kubernetes"])
	}
}

func TestResultsResponse(t *testing.T) {
	resp := ResultsResponse{
		Results:    map[string]int64{"golang": 10, "kubernetes": 7, "microservices": 3},
		TotalVotes: 20,
		Version:    15,
	}

	data, _ := json.Marshal(resp)
	var decoded ResultsResponse
	json.Unmarshal(data, &decoded)

	if decoded.TotalVotes != 20 {
		t.Errorf("expected TotalVotes=20, got %d", decoded.TotalVotes)
	}
	if decoded.Version != 15 {
		t.Errorf("expected Version=15, got %d", decoded.Version)
	}
	if decoded.Results["golang"] != 10 {
		t.Errorf("expected golang=10, got %d", decoded.Results["golang"])
	}
}

func TestUserVoteResponse(t *testing.T) {
	tests := []struct {
		name     string
		input    UserVoteResponse
		hasVoted bool
		topicID  string
	}{
		{
			name:     "has voted",
			input:    UserVoteResponse{HasVoted: true, TopicID: "golang", Version: 5},
			hasVoted: true,
			topicID:  "golang",
		},
		{
			name:     "not voted",
			input:    UserVoteResponse{HasVoted: false, Version: 5},
			hasVoted: false,
			topicID:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, _ := json.Marshal(tt.input)
			var decoded UserVoteResponse
			json.Unmarshal(data, &decoded)

			if decoded.HasVoted != tt.hasVoted {
				t.Errorf("expected HasVoted=%v, got %v", tt.hasVoted, decoded.HasVoted)
			}
			if decoded.TopicID != tt.topicID {
				t.Errorf("expected TopicID=%q, got %q", tt.topicID, decoded.TopicID)
			}
		})
	}
}

func TestErrorResponse(t *testing.T) {
	errResp := ErrorResponse{
		Error:   "Bad Request",
		Message: "X-User-ID header is required",
	}

	data, _ := json.Marshal(errResp)
	var decoded ErrorResponse
	json.Unmarshal(data, &decoded)

	if decoded.Error != "Bad Request" {
		t.Errorf("expected Error='Bad Request', got %q", decoded.Error)
	}
	if decoded.Message != "X-User-ID header is required" {
		t.Errorf("expected Message='X-User-ID header is required', got %q", decoded.Message)
	}
}

func TestTopicAndTopicsResponse(t *testing.T) {
	topics := []Topic{
		{ID: "golang", Name: "Go Programming Language", Votes: 10},
		{ID: "kubernetes", Name: "Kubernetes & Cloud Native", Votes: 7},
	}

	resp := TopicsResponse{Topics: topics}

	data, _ := json.Marshal(resp)
	var decoded TopicsResponse
	json.Unmarshal(data, &decoded)

	if len(decoded.Topics) != 2 {
		t.Errorf("expected 2 topics, got %d", len(decoded.Topics))
	}
	if decoded.Topics[0].ID != "golang" {
		t.Errorf("expected first topic ID='golang', got %q", decoded.Topics[0].ID)
	}
	if decoded.Topics[0].Votes != 10 {
		t.Errorf("expected first topic Votes=10, got %d", decoded.Topics[0].Votes)
	}
	if decoded.Topics[1].Name != "Kubernetes & Cloud Native" {
		t.Errorf("expected second topic Name='Kubernetes & Cloud Native', got %q", decoded.Topics[1].Name)
	}
}
