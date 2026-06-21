package model

// VoteRequest represents an HTTP vote request
type VoteRequest struct {
	UserID  string `json:"user_id"`
	TopicID string `json:"topic_id"`
	Topic   string `json:"topic"`
}

// VoteResponse represents an HTTP vote response
type VoteResponse struct {
	Success bool             `json:"success"`
	Message string           `json:"message"`
	Results map[string]int64 `json:"results"`
	Version int64            `json:"version"`
}

// ResultsResponse represents the voting results
type ResultsResponse struct {
	Results    map[string]int64 `json:"results"`
	TotalVotes int64            `json:"total_votes"`
	Version    int64            `json:"version"`
}

// UserVoteResponse represents a user's vote status
type UserVoteResponse struct {
	HasVoted bool   `json:"has_voted"`
	TopicID  string `json:"topic_id,omitempty"`
	Version  int64  `json:"version"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
}

// Topic represents a voting topic
type Topic struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Votes int64  `json:"votes"`
}

// TopicsResponse represents the list of available topics
type TopicsResponse struct {
	Topics []Topic `json:"topics"`
}
