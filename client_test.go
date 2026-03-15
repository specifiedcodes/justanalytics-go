package justanalytics

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestClient_Init_RequiredFields(t *testing.T) {
	tests := []struct {
		name string
		opts Options
		want string
	}{
		{"missing SiteID", Options{APIKey: "key", ServiceName: "svc"}, "SiteID"},
		{"missing APIKey", Options{SiteID: "site", ServiceName: "svc"}, "APIKey"},
		{"missing ServiceName", Options{SiteID: "site", APIKey: "key"}, "ServiceName"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewClient()
			err := c.Init(tt.opts)
			if err == nil {
				t.Fatal("expected error")
			}
			if !contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want to contain %q", err.Error(), tt.want)
			}
		})
	}
}

func TestClient_Init_DoubleInit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	c := NewClient()
	err := c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	if err != nil {
		t.Fatalf("first Init: %v", err)
	}

	err = c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	if err == nil {
		t.Fatal("second Init should return error")
	}

	c.Close()
}

func TestClient_IsInitialized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	c := NewClient()
	if c.IsInitialized() {
		t.Error("should not be initialized before Init")
	}

	c.Init(Options{SiteID: "s", APIKey: "k", ServiceName: "sv", ServerURL: server.URL})
	if !c.IsInitialized() {
		t.Error("should be initialized after Init")
	}

	c.Close()
	if c.IsInitialized() {
		t.Error("should not be initialized after Close")
	}
}

func TestClient_StartSpan_Basic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	c := NewClient()
	c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "test-svc",
		ServerURL:   server.URL,
	})
	defer c.Close()

	ctx := context.Background()
	ctx, span := c.StartSpan(ctx, "test-operation")

	if span == nil {
		t.Fatal("span should not be nil")
	}
	if span.OperationName() != "test-operation" {
		t.Errorf("operationName = %q", span.OperationName())
	}

	// Span should be in context
	fromCtx := SpanFromContext(ctx)
	if fromCtx == nil {
		t.Fatal("span should be in context")
	}
	if fromCtx.ID() != span.ID() {
		t.Error("context span should match created span")
	}

	span.End()
	c.EndSpan(span)
}

func TestClient_StartSpan_NestedParentChild(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	c := NewClient()
	c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer c.Close()

	ctx := context.Background()
	ctx, parent := c.StartSpan(ctx, "parent")

	ctx, child := c.StartSpan(ctx, "child")

	if child.TraceID() != parent.TraceID() {
		t.Error("child should inherit parent's traceID")
	}
	if child.ParentSpanID() != parent.ID() {
		t.Errorf("child parentSpanID = %q, want %q", child.ParentSpanID(), parent.ID())
	}

	child.End()
	c.EndSpan(child)
	parent.End()
	c.EndSpan(parent)
}

func TestClient_StartSpan_WithOptions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	c := NewClient()
	c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		Environment: "test",
		Release:     "1.0.0",
		ServerURL:   server.URL,
	})
	defer c.Close()

	ctx := context.Background()
	_, span := c.StartSpan(ctx, "op",
		WithSpanKind(SpanKindServer),
		WithAttributes(map[string]interface{}{"custom": "attr"}),
	)

	payload := span.toPayload()
	if payload.Kind != SpanKindServer {
		t.Errorf("kind = %q, want server", payload.Kind)
	}
	if payload.Attributes["custom"] != "attr" {
		t.Error("custom attribute missing")
	}
	if payload.Attributes["environment"] != "test" {
		t.Error("environment attribute missing")
	}
	if payload.Attributes["release"] != "1.0.0" {
		t.Error("release attribute missing")
	}

	span.End()
}

func TestClient_StartSpan_InheritsContextTags(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	c := NewClient()
	c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer c.Close()

	ctx := context.Background()
	ctx = SetTag(ctx, "tenant", "acme")
	_, span := c.StartSpan(ctx, "op")

	payload := span.toPayload()
	if payload.Attributes["tenant"] != "acme" {
		t.Error("context tag should be inherited as attribute")
	}

	span.End()
}

func TestClient_CaptureException(t *testing.T) {
	var mu sync.Mutex
	var receivedError errorPayload

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ingest/errors" {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			json.Unmarshal(body, &receivedError)
			mu.Unlock()
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	c := NewClient()
	c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "test-svc",
		Environment: "test",
		ServerURL:   server.URL,
	})
	defer c.Close()

	ctx := context.Background()
	testErr := errors.New("something went wrong")
	eventID := c.CaptureException(ctx, testErr,
		WithTags(map[string]string{"module": "payments"}),
		WithExtra(map[string]interface{}{"orderId": "123"}),
	)

	if eventID == "" {
		t.Error("expected non-empty eventID")
	}

	// Flush to ensure delivery
	c.Flush()
	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if receivedError.Error.Message != "something went wrong" {
		t.Errorf("error message = %q", receivedError.Error.Message)
	}
	if receivedError.Context.ServiceName != "test-svc" {
		t.Errorf("serviceName = %q", receivedError.Context.ServiceName)
	}
	if receivedError.Context.Runtime != "go" {
		t.Errorf("runtime = %q", receivedError.Context.Runtime)
	}
}

func TestClient_CaptureException_NilError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	c := NewClient()
	c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer c.Close()

	eventID := c.CaptureException(context.Background(), nil)
	if eventID != "" {
		t.Error("nil error should return empty eventID")
	}
}

func TestClient_CaptureException_WithTraceContext(t *testing.T) {
	var mu sync.Mutex
	var receivedError errorPayload

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ingest/errors" {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			json.Unmarshal(body, &receivedError)
			mu.Unlock()
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	c := NewClient()
	c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer c.Close()

	ctx := context.Background()
	ctx, span := c.StartSpan(ctx, "handler")

	c.CaptureException(ctx, errors.New("boom"))
	c.Flush()
	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if receivedError.Trace == nil {
		t.Fatal("trace should be attached")
	}
	if receivedError.Trace.TraceID == nil || *receivedError.Trace.TraceID != span.TraceID() {
		t.Error("traceID should match span's traceID")
	}

	span.End()
}

func TestClient_CaptureMessage(t *testing.T) {
	var mu sync.Mutex
	var receivedError errorPayload

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ingest/errors" {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			json.Unmarshal(body, &receivedError)
			mu.Unlock()
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	c := NewClient()
	c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer c.Close()

	eventID := c.CaptureMessage(context.Background(), "rate limit exceeded", ErrorLevelWarning)

	if eventID == "" {
		t.Error("expected non-empty eventID")
	}

	c.Flush()
	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if receivedError.Error.Message != "rate limit exceeded" {
		t.Errorf("message = %q", receivedError.Error.Message)
	}
	if receivedError.Error.Type != "Message" {
		t.Errorf("type = %q, want Message", receivedError.Error.Type)
	}
}

func TestClient_Disabled(t *testing.T) {
	enabled := false
	c := NewClient()
	err := c.Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		Enabled:     &enabled,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	ctx := context.Background()
	ctx, span := c.StartSpan(ctx, "op")
	if span == nil {
		t.Fatal("span should not be nil even when disabled")
	}

	eventID := c.CaptureException(ctx, errors.New("err"))
	if eventID != "" {
		t.Error("disabled client should return empty eventID")
	}

	// Should not panic
	c.Flush()
	span.End()
}

func TestClient_Close_BeforeInit(t *testing.T) {
	c := NewClient()
	c.Close() // should not panic
}

func TestClient_StartSpan_BeforeInit(t *testing.T) {
	c := NewClient()
	ctx := context.Background()
	ctx, span := c.StartSpan(ctx, "op")
	if span == nil {
		t.Fatal("span should not be nil even before init")
	}
	span.End()
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
