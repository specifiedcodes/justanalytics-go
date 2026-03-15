package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	justanalytics "github.com/justanalyticsapp/justanalytics-go"
)

func TestChiMiddleware_CreatesSpan(t *testing.T) {
	var ctxSpan *justanalytics.Span
	handler := ChiMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

func TestChiMiddleware_ErrorStatus(t *testing.T) {
	handler := ChiMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/orders", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestChiMiddleware_WithTraceparent(t *testing.T) {
	var ctxSpan *justanalytics.Span
	handler := ChiMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxSpan = justanalytics.SpanFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if ctxSpan == nil {
		t.Error("expected span in context")
	}
}

func TestChiResponseWriter_DefaultStatus(t *testing.T) {
	rr := httptest.NewRecorder()
	rw := &chiResponseWriter{ResponseWriter: rr, statusCode: http.StatusOK}

	rw.Write([]byte("test"))

	if rw.statusCode != http.StatusOK {
		t.Errorf("statusCode = %d, want 200", rw.statusCode)
	}
}

func TestChiResponseWriter_CapturesStatus(t *testing.T) {
	rr := httptest.NewRecorder()
	rw := &chiResponseWriter{ResponseWriter: rr, statusCode: http.StatusOK}

	rw.WriteHeader(http.StatusNotFound)

	if rw.statusCode != http.StatusNotFound {
		t.Errorf("statusCode = %d, want 404", rw.statusCode)
	}
}

func TestChiRoutePattern_NoRouteContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	pattern := chiRoutePattern(req)
	if pattern != "" {
		t.Errorf("expected empty pattern, got %q", pattern)
	}
}
