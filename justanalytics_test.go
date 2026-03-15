package justanalytics

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// resetGlobalClient replaces the global client for test isolation.
func resetGlobalClient() {
	globalClient = NewClient()
}

func TestInit_GlobalClient(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	if IsInitialized() {
		t.Error("should not be initialized")
	}

	err := Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}

	if !IsInitialized() {
		t.Error("should be initialized after Init")
	}

	Close()

	if IsInitialized() {
		t.Error("should not be initialized after Close")
	}
}

func TestStartSpan_Global(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer Close()

	ctx := context.Background()
	ctx, span := StartSpan(ctx, "global-op")
	if span == nil {
		t.Fatal("span should not be nil")
	}

	span.SetAttribute("key", "value")
	span.End()
	EndSpan(span)
}

func TestCaptureException_Global(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer Close()

	ctx := context.Background()
	eventID := CaptureException(ctx, errors.New("test error"))
	if eventID == "" {
		t.Error("expected non-empty eventID")
	}
}

func TestCaptureMessage_Global(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer Close()

	ctx := context.Background()
	eventID := CaptureMessage(ctx, "hello", ErrorLevelInfo)
	if eventID == "" {
		t.Error("expected non-empty eventID")
	}
}

func TestRecordMetric_Global(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer Close()

	// Should not panic
	RecordMetric("custom.queue", 42, map[string]interface{}{"queue": "emails"})
	Flush()
}

func TestRecordLog_Global(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer Close()

	ctx := context.Background()
	RecordLog(ctx, "info", "test log", map[string]interface{}{"key": "value"})
	Flush()
}

func TestRecordLog_WithTraceContext(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	Init(Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "svc",
		ServerURL:   server.URL,
	})
	defer Close()

	ctx := context.Background()
	ctx, span := StartSpan(ctx, "handler")

	RecordLog(ctx, "info", "within trace", nil)

	span.End()
	EndSpan(span)
	Flush()
}

func TestFlush_BeforeInit(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	// Should not panic
	Flush()
}

func TestClose_BeforeInit(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	// Should not panic
	Close()
}

func TestRecordMetric_BeforeInit(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	// Should not panic
	RecordMetric("test", 1.0, nil)
}

func TestRecordLog_BeforeInit(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	// Should not panic
	RecordLog(context.Background(), "info", "test", nil)
}

func TestStartSpan_Global_BeforeInit(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	ctx := context.Background()
	ctx, span := StartSpan(ctx, "op")
	if span == nil {
		t.Fatal("span should not be nil even before init")
	}
	span.End()
}

func TestEndToEnd_SpanDelivery(t *testing.T) {
	resetGlobalClient()
	defer resetGlobalClient()

	received := make(chan bool, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ingest/spans" {
			select {
			case received <- true:
			default:
			}
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	Init(Options{
		SiteID:        "site",
		APIKey:        "key",
		ServiceName:   "svc",
		ServerURL:     server.URL,
		FlushInterval: 50 * time.Millisecond,
	})
	defer Close()

	ctx := context.Background()
	ctx, span := StartSpan(ctx, "e2e-test")
	span.SetAttribute("test", true)
	span.End()
	EndSpan(span)

	select {
	case <-received:
		// OK
	case <-time.After(2 * time.Second):
		t.Error("timeout waiting for span delivery")
	}
}
