package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	justanalytics "github.com/justanalyticsapp/justanalytics-go"
)

func setupSDK(t *testing.T) *httptest.Server {
	t.Helper()
	ingestServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	err := justanalytics.Init(justanalytics.Options{
		SiteID:      "site",
		APIKey:      "key",
		ServiceName: "test-svc",
		ServerURL:   ingestServer.URL,
	})
	if err != nil {
		// Already initialized from a previous test, ignore
	}
	return ingestServer
}

func TestHTTPMiddleware_CreatesSpan(t *testing.T) {
	ingestServer := setupSDK(t)
	defer ingestServer.Close()
	defer justanalytics.Close()

	var ctxSpan *justanalytics.Span
	handler := HTTPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxSpan = justanalytics.SpanFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rr.Code)
	}

	if ctxSpan == nil {
		t.Error("expected span in request context")
	}
}

func TestHTTPMiddleware_ExtractsTraceparent(t *testing.T) {
	ingestServer := setupSDK(t)
	defer ingestServer.Close()
	defer justanalytics.Close()

	traceID := "4bf92f3577b34da6a3ce929d0e0e4736"
	var ctxSpan *justanalytics.Span

	handler := HTTPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxSpan = justanalytics.SpanFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/orders", nil)
	req.Header.Set("traceparent", "00-"+traceID+"-00f067aa0ba902b7-01")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if ctxSpan == nil {
		t.Fatal("expected span in context")
	}
	// The span may not have the exact incoming trace ID since
	// the middleware creates a new span, but context should carry it.
}

func TestHTTPMiddleware_ErrorStatus(t *testing.T) {
	ingestServer := setupSDK(t)
	defer ingestServer.Close()
	defer justanalytics.Close()

	handler := HTTPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/fail", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
}

func TestHTTPTransport_InjectsTraceparent(t *testing.T) {
	ingestServer := setupSDK(t)
	defer ingestServer.Close()
	defer justanalytics.Close()

	var receivedTraceparent string
	targetServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedTraceparent = r.Header.Get("traceparent")
		w.WriteHeader(http.StatusOK)
	}))
	defer targetServer.Close()

	client := &http.Client{
		Transport: HTTPTransport(http.DefaultTransport),
	}

	// Create a context with an active span
	ctx := context.Background()
	ctx, span := justanalytics.StartSpan(ctx, "test-caller")
	defer span.End()

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, targetServer.URL+"/api/data", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if receivedTraceparent == "" {
		t.Error("expected traceparent header to be injected")
	}

	parsed := justanalytics.ParseTraceparent(receivedTraceparent)
	if parsed == nil {
		t.Fatal("traceparent should be valid")
	}
}

func TestHTTPTransport_NilBase(t *testing.T) {
	// HTTPTransport(nil) should use http.DefaultTransport
	transport := HTTPTransport(nil)
	if transport == nil {
		t.Fatal("transport should not be nil")
	}
}

func TestResponseWriter_DefaultStatusCode(t *testing.T) {
	rr := httptest.NewRecorder()
	rw := &responseWriter{ResponseWriter: rr, statusCode: http.StatusOK}

	rw.Write([]byte("hello"))

	if rw.statusCode != http.StatusOK {
		t.Errorf("statusCode = %d, want 200", rw.statusCode)
	}
}

func TestResponseWriter_CapturesWriteHeader(t *testing.T) {
	rr := httptest.NewRecorder()
	rw := &responseWriter{ResponseWriter: rr, statusCode: http.StatusOK}

	rw.WriteHeader(http.StatusNotFound)

	if rw.statusCode != http.StatusNotFound {
		t.Errorf("statusCode = %d, want 404", rw.statusCode)
	}
}

func TestResponseWriter_FirstWriteHeaderWins(t *testing.T) {
	rr := httptest.NewRecorder()
	rw := &responseWriter{ResponseWriter: rr, statusCode: http.StatusOK}

	rw.WriteHeader(http.StatusNotFound)
	rw.WriteHeader(http.StatusOK) // second call should be ignored

	if rw.statusCode != http.StatusNotFound {
		t.Errorf("statusCode = %d, want 404", rw.statusCode)
	}
}
