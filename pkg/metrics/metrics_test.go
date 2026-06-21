package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// Helper to get counter value
func getCounterValue(counter prometheus.Counter) float64 {
	var metric dto.Metric
	counter.Write(&metric)
	return metric.Counter.GetValue()
}

// Helper to get counter vec value
func getCounterVecValue(counterVec *prometheus.CounterVec, labels ...string) float64 {
	var metric dto.Metric
	counterVec.WithLabelValues(labels...).Write(&metric)
	return metric.Counter.GetValue()
}

// Helper to get gauge value
func getGaugeValue(gauge prometheus.Gauge) float64 {
	var metric dto.Metric
	gauge.Write(&metric)
	return metric.Gauge.GetValue()
}

func TestHTTPMetricsRegistered(t *testing.T) {
	// Verify that HTTP metrics are registered and can be incremented
	HTTPRequestsTotal.WithLabelValues("GET", "/api/vote", "200").Inc()
	HTTPRequestsTotal.WithLabelValues("POST", "/api/vote", "201").Inc()

	val := getCounterVecValue(HTTPRequestsTotal, "GET", "/api/vote", "200")
	if val != 1 {
		t.Errorf("expected GET /api/vote 200 count=1, got %f", val)
	}

	val = getCounterVecValue(HTTPRequestsTotal, "POST", "/api/vote", "201")
	if val != 1 {
		t.Errorf("expected POST /api/vote 201 count=1, got %f", val)
	}
}

func TestHTTPRequestDuration(t *testing.T) {
	// Verify histogram can be observed
	HTTPRequestDuration.WithLabelValues("GET", "/api/results", "200").Observe(0.5)
	HTTPRequestDuration.WithLabelValues("GET", "/api/results", "200").Observe(1.0)

	// Just verify no panic, histogram values are harder to assert
}

func TestGRPCMetricsRegistered(t *testing.T) {
	GRPCRequestsTotal.WithLabelValues("CastVote", "0").Inc()
	GRPCRequestsTotal.WithLabelValues("GetResults", "0").Inc()

	val := getCounterVecValue(GRPCRequestsTotal, "CastVote", "0")
	if val != 1 {
		t.Errorf("expected CastVote count=1, got %f", val)
	}

	val = getCounterVecValue(GRPCRequestsTotal, "GetResults", "0")
	if val != 1 {
		t.Errorf("expected GetResults count=1, got %f", val)
	}
}

func TestGRPCRequestDuration(t *testing.T) {
	GRPCRequestDuration.WithLabelValues("CastVote", "0").Observe(0.1)
	GRPCRequestDuration.WithLabelValues("GetResults", "0").Observe(0.2)
}

func TestVotesCast(t *testing.T) {
	VotesCast.WithLabelValues("golang").Inc()
	VotesCast.WithLabelValues("kubernetes").Add(3)
	VotesCast.WithLabelValues("microservices").Inc()

	val := getCounterVecValue(VotesCast, "golang")
	if val != 1 {
		t.Errorf("expected golang votes=1, got %f", val)
	}

	val = getCounterVecValue(VotesCast, "kubernetes")
	if val != 3 {
		t.Errorf("expected kubernetes votes=3, got %f", val)
	}

	val = getCounterVecValue(VotesCast, "microservices")
	if val != 1 {
		t.Errorf("expected microservices votes=1, got %f", val)
	}
}

func TestVoteErrors(t *testing.T) {
	VoteErrors.WithLabelValues("duplicate").Inc()
	VoteErrors.WithLabelValues("invalid_topic").Inc()
	VoteErrors.WithLabelValues("network").Add(2)

	val := getCounterVecValue(VoteErrors, "duplicate")
	if val != 1 {
		t.Errorf("expected duplicate errors=1, got %f", val)
	}

	val = getCounterVecValue(VoteErrors, "network")
	if val != 2 {
		t.Errorf("expected network errors=2, got %f", val)
	}
}

func TestActiveConnections(t *testing.T) {
	ActiveConnections.Set(5)
	val := getGaugeValue(ActiveConnections)
	if val != 5 {
		t.Errorf("expected active connections=5, got %f", val)
	}

	ActiveConnections.Set(3)
	val = getGaugeValue(ActiveConnections)
	if val != 3 {
		t.Errorf("expected active connections=3, got %f", val)
	}

	ActiveConnections.Dec()
	val = getGaugeValue(ActiveConnections)
	if val != 2 {
		t.Errorf("expected active connections=2 after dec, got %f", val)
	}

	ActiveConnections.Inc()
	val = getGaugeValue(ActiveConnections)
	if val != 3 {
		t.Errorf("expected active connections=3 after inc, got %f", val)
	}
}

func TestRedisOperationDuration(t *testing.T) {
	RedisOperationDuration.WithLabelValues("cast_vote").Observe(0.01)
	RedisOperationDuration.WithLabelValues("get_results").Observe(0.005)
	RedisOperationDuration.WithLabelValues("cancel_vote").Observe(0.02)
}

func TestIdempotencyHits(t *testing.T) {
	IdempotencyHits.Inc()
	val := getCounterValue(IdempotencyHits)
	if val != 1 {
		t.Errorf("expected idempotency hits=1, got %f", val)
	}

	IdempotencyHits.Add(3)
	val = getCounterValue(IdempotencyHits)
	if val != 4 {
		t.Errorf("expected idempotency hits=4, got %f", val)
	}
}

func TestMultipleLabelCombinations(t *testing.T) {
	// Test various HTTP method/path/status combinations
	combinations := []struct {
		method string
		path   string
		status string
	}{
		{"GET", "/api/topics", "200"},
		{"POST", "/api/vote", "200"},
		{"POST", "/api/vote", "400"},
		{"POST", "/api/vote", "500"},
		{"GET", "/api/results", "200"},
		{"POST", "/api/cancel-vote", "200"},
	}

	for _, c := range combinations {
		HTTPRequestsTotal.WithLabelValues(c.method, c.path, c.status).Inc()
	}

	// Verify each combination
	for _, c := range combinations {
		val := getCounterVecValue(HTTPRequestsTotal, c.method, c.path, c.status)
		if val != 1 {
			t.Errorf("expected %s %s %s count=1, got %f", c.method, c.path, c.status, val)
		}
	}
}
