package justanalytics

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestBatchTransport_EnqueueAndFlushSpans(t *testing.T) {
	var mu sync.Mutex
	var received []map[string]interface{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]interface{}
		json.Unmarshal(body, &payload)
		mu.Lock()
		received = append(received, payload)
		mu.Unlock()

		// Verify headers
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Content-Type = %q", r.Header.Get("Content-Type"))
		}
		if r.Header.Get("X-Site-ID") != "site123" {
			t.Errorf("X-Site-ID = %q", r.Header.Get("X-Site-ID"))
		}
		if r.Header.Get("User-Agent") != "justanalytics-go/"+Version {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}

		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()

	tr := newBatchTransport(transportConfig{
		serverURL:     server.URL,
		apiKey:        "test-key",
		siteID:        "site123",
		debug:         false,
		flushInterval: 100 * time.Millisecond,
		maxBatchSize:  100,
	})

	// Enqueue a span
	span := newSpan("test-op", "test-svc", SpanKindInternal, GenerateTraceID(), "", nil)
	span.End()
	tr.enqueueSpan(span.toPayload())

	// Wait for flush
	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	count := len(received)
	mu.Unlock()

	if count == 0 {
		t.Error("expected at least one flush")
	}

	tr.stop()
}

func TestBatchTransport_EnqueueAndFlushErrors(t *testing.T) {
	var mu sync.Mutex
	var receivedPaths []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		receivedPaths = append(receivedPaths, r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	tr := newBatchTransport(transportConfig{
		serverURL:     server.URL,
		apiKey:        "test-key",
		siteID:        "site123",
		debug:         false,
		flushInterval: 100 * time.Millisecond,
		maxBatchSize:  100,
	})

	// Enqueue an error
	tr.enqueueError(errorPayload{
		EventID:   generateEventID(),
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
	})

	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	foundErrorPath := false
	for _, p := range receivedPaths {
		if p == "/api/ingest/errors" {
			foundErrorPath = true
		}
	}
	mu.Unlock()

	if !foundErrorPath {
		t.Error("expected error to be sent to /api/ingest/errors")
	}

	tr.stop()
}

func TestBatchTransport_EnqueueAndFlushLogs(t *testing.T) {
	var mu sync.Mutex
	var receivedPaths []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		receivedPaths = append(receivedPaths, r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	tr := newBatchTransport(transportConfig{
		serverURL:     server.URL,
		apiKey:        "test-key",
		siteID:        "site123",
		debug:         false,
		flushInterval: 100 * time.Millisecond,
		maxBatchSize:  100,
	})

	tr.enqueueLog(logPayload{
		Level:       "info",
		Message:     "test message",
		Timestamp:   time.Now().UTC().Format(time.RFC3339Nano),
		ServiceName: "test-svc",
	})

	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	foundLogPath := false
	for _, p := range receivedPaths {
		if p == "/api/ingest/logs" {
			foundLogPath = true
		}
	}
	mu.Unlock()

	if !foundLogPath {
		t.Error("expected log to be sent to /api/ingest/logs")
	}

	tr.stop()
}

func TestBatchTransport_EnqueueAndFlushMetrics(t *testing.T) {
	var mu sync.Mutex
	var receivedPaths []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		receivedPaths = append(receivedPaths, r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	tr := newBatchTransport(transportConfig{
		serverURL:     server.URL,
		apiKey:        "test-key",
		siteID:        "site123",
		debug:         false,
		flushInterval: 100 * time.Millisecond,
		maxBatchSize:  100,
	})

	tr.enqueueMetric(metricPayload{
		MetricName:  "test.metric",
		Value:       42.0,
		ServiceName: "test-svc",
		Timestamp:   time.Now().UTC().Format(time.RFC3339Nano),
	})

	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	foundMetricPath := false
	for _, p := range receivedPaths {
		if p == "/api/ingest/metrics" {
			foundMetricPath = true
		}
	}
	mu.Unlock()

	if !foundMetricPath {
		t.Error("expected metric to be sent to /api/ingest/metrics")
	}

	tr.stop()
}

func TestBatchTransport_GracefulShutdown(t *testing.T) {
	var mu sync.Mutex
	spanCount := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ingest/spans" {
			body, _ := io.ReadAll(r.Body)
			var payload struct {
				Spans []interface{} `json:"spans"`
			}
			json.Unmarshal(body, &payload)
			mu.Lock()
			spanCount += len(payload.Spans)
			mu.Unlock()
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	tr := newBatchTransport(transportConfig{
		serverURL:     server.URL,
		apiKey:        "test-key",
		siteID:        "site123",
		debug:         false,
		flushInterval: 10 * time.Second, // Long interval so only stop() triggers flush
		maxBatchSize:  1000,
	})

	// Enqueue spans
	for i := 0; i < 5; i++ {
		s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
		s.End()
		tr.enqueueSpan(s.toPayload())
	}

	// Stop should flush remaining spans
	tr.stop()

	mu.Lock()
	got := spanCount
	mu.Unlock()

	if got != 5 {
		t.Errorf("spanCount = %d, want 5", got)
	}
}

func TestBatchTransport_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	tr := newBatchTransport(transportConfig{
		serverURL:     server.URL,
		apiKey:        "test-key",
		siteID:        "site123",
		debug:         true,
		flushInterval: 50 * time.Millisecond,
		maxBatchSize:  100,
	})

	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
	s.End()
	tr.enqueueSpan(s.toPayload())

	// Should not panic on server error
	time.Sleep(100 * time.Millisecond)
	tr.stop()
}

func TestBatchTransport_NetworkError(t *testing.T) {
	// Server that immediately closes connection
	tr := newBatchTransport(transportConfig{
		serverURL:     "http://localhost:1", // nothing listening
		apiKey:        "test-key",
		siteID:        "site123",
		debug:         true,
		flushInterval: 50 * time.Millisecond,
		maxBatchSize:  100,
	})

	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
	s.End()
	tr.enqueueSpan(s.toPayload())

	// Should not panic on network error
	time.Sleep(100 * time.Millisecond)
	tr.stop()
}

func TestBatchTransport_SizeTrigger(t *testing.T) {
	var mu sync.Mutex
	flushCount := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ingest/spans" {
			mu.Lock()
			flushCount++
			mu.Unlock()
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	tr := newBatchTransport(transportConfig{
		serverURL:     server.URL,
		apiKey:        "test-key",
		siteID:        "site123",
		debug:         false,
		flushInterval: 10 * time.Second, // Long interval
		maxBatchSize:  5,                // Small batch size
	})

	// Enqueue more than maxBatchSize spans
	for i := 0; i < 6; i++ {
		s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
		s.End()
		tr.enqueueSpan(s.toPayload())
	}

	// Give some time for the size-triggered flush
	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	got := flushCount
	mu.Unlock()

	if got == 0 {
		t.Error("expected size-triggered flush")
	}

	tr.stop()
}
