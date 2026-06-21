package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORSMiddleware(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		expectedStatus int
		checkHeaders   bool
	}{
		{
			name:           "GET request adds CORS headers",
			method:         http.MethodGet,
			expectedStatus: http.StatusOK,
			checkHeaders:   true,
		},
		{
			name:           "OPTIONS request returns 200",
			method:         http.MethodOptions,
			expectedStatus: http.StatusOK,
			checkHeaders:   true,
		},
		{
			name:           "POST request adds CORS headers",
			method:         http.MethodPost,
			expectedStatus: http.StatusOK,
			checkHeaders:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := CORSMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("ok"))
			}))

			req := httptest.NewRequest(tt.method, "/api/vote", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, rec.Code)
			}

			if tt.checkHeaders {
				if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
					t.Error("expected Access-Control-Allow-Origin: *")
				}
				if rec.Header().Get("Access-Control-Allow-Methods") == "" {
					t.Error("expected Access-Control-Allow-Methods header")
				}
				if rec.Header().Get("Access-Control-Allow-Headers") == "" {
					t.Error("expected Access-Control-Allow-Headers header")
				}
				if rec.Header().Get("Access-Control-Expose-Headers") == "" {
					t.Error("expected Access-Control-Expose-Headers header")
				}
			}
		})
	}
}

func TestCORSMiddlewareNextHandlerCalled(t *testing.T) {
	called := false
	handler := CORSMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/vote", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if !called {
		t.Error("expected next handler to be called for GET request")
	}
}

func TestCORSMiddlewareOptionsDoesNotCallNext(t *testing.T) {
	called := false
	handler := CORSMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	req := httptest.NewRequest(http.MethodOptions, "/api/vote", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if called {
		t.Error("expected next handler NOT to be called for OPTIONS request")
	}
	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200 for OPTIONS, got %d", rec.Code)
	}
}

func TestMetricsMiddleware(t *testing.T) {
	handler := MetricsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/vote", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if rec.Body.String() != "ok" {
		t.Errorf("expected body 'ok', got %q", rec.Body.String())
	}
}

func TestMetricsMiddlewareCapturesStatus(t *testing.T) {
	handler := MetricsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte("bad request"))
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/vote", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestGetRoutePattern(t *testing.T) {
	tests := []struct {
		path     string
		expected string
	}{
		{"/api/vote", "/api/vote"},
		{"/api/results", "/api/results"},
		{"/api/user/vote", "/api/user"},
		{"/api/results/stream", "/api/results"},
		{"/metrics", "/metrics"},
		{"/", "/"},
		{"/static/js/app.js", "/static/js/app.js"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			result := getRoutePattern(req)
			if result != tt.expected {
				t.Errorf("getRoutePattern(%q) = %q, want %q", tt.path, result, tt.expected)
			}
		})
	}
}

func TestResponseWriter(t *testing.T) {
	// Use httptest.ResponseRecorder as the underlying ResponseWriter
	rec := httptest.NewRecorder()
	rw := &responseWriter{ResponseWriter: rec}

	// Test default status code
	if rw.statusCode != 0 {
		t.Errorf("expected default statusCode=0, got %d", rw.statusCode)
	}

	// Test WriteHeader captures status
	rw.WriteHeader(http.StatusNotFound)
	if rw.statusCode != http.StatusNotFound {
		t.Errorf("expected statusCode=404, got %d", rw.statusCode)
	}
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected underlying recorder status=404, got %d", rec.Code)
	}

	// Test WriteHeader can be called multiple times
	// Note: responseWriter only calls underlying WriteHeader once (when statusCode is 0)
	// Subsequent calls only update the local statusCode field
	rw.WriteHeader(http.StatusInternalServerError)
	if rw.statusCode != http.StatusInternalServerError {
		t.Errorf("expected statusCode=500, got %d", rw.statusCode)
	}
	// The underlying recorder should still have the first status code
	// because responseWriter only delegates to underlying on first call
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected underlying recorder status=404 (first call), got %d", rec.Code)
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	handler := RateLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/vote", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if rec.Body.String() != "ok" {
		t.Errorf("expected body 'ok', got %q", rec.Body.String())
	}
}

func TestRateLimitMiddlewareMultipleRequests(t *testing.T) {
	handler := RateLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 10; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/vote", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("request %d: expected 200, got %d", i, rec.Code)
		}
	}
}

func TestMiddlewareChain(t *testing.T) {
	// Test that multiple middleware can be chained
	finalHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Custom", "value")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	handler := LoggingMiddleware(MetricsMiddleware(CORSMiddleware(finalHandler)))

	req := httptest.NewRequest(http.MethodGet, "/api/vote", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("expected CORS header from middleware chain")
	}
	if rec.Header().Get("X-Custom") != "value" {
		t.Error("expected custom header from final handler")
	}
	if rec.Body.String() != "ok" {
		t.Errorf("expected body 'ok', got %q", rec.Body.String())
	}
}
