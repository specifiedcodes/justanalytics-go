package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	justanalytics "github.com/justanalyticsapp/justanalytics-go"
)

func TestEchoHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/users/123", nil)

	ctx, span, cleanup := EchoHandler(req, "/api/users/:id")

	if ctx == nil {
		t.Error("ctx should not be nil")
	}
	if span == nil {
		t.Error("span should not be nil")
	}

	// Simulate handler completion
	cleanup(http.StatusOK, nil)

	if !span.IsEnded() {
		t.Error("span should be ended after cleanup")
	}
}

func TestEchoHandler_ErrorStatus(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/fail", nil)

	_, span, cleanup := EchoHandler(req, "/api/fail")

	cleanup(http.StatusInternalServerError, nil)

	if !span.IsEnded() {
		t.Error("span should be ended")
	}
}

func TestEchoHandler_WithError(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/error", nil)

	_, span, cleanup := EchoHandler(req, "/api/error")

	cleanup(http.StatusInternalServerError, context.DeadlineExceeded)

	if !span.IsEnded() {
		t.Error("span should be ended")
	}
}

func TestEchoHandler_EmptyPath(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/orders", nil)

	_, span, cleanup := EchoHandler(req, "")

	cleanup(http.StatusCreated, nil)

	if !span.IsEnded() {
		t.Error("span should be ended")
	}
}

func TestEchoHandler_WithTraceparent(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")

	ctxVal, span, cleanup := EchoHandler(req, "/api/users")

	if ctxVal == nil {
		t.Error("ctx should not be nil")
	}

	_ = span

	cleanup(http.StatusOK, nil)
}

func TestEchoHandler_ContextCarriesSpan(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)

	ctxVal, _, cleanup := EchoHandler(req, "/api/test")
	defer cleanup(http.StatusOK, nil)

	// The returned context value should allow extracting the span
	if ctx, ok := ctxVal.(context.Context); ok {
		span := justanalytics.SpanFromContext(ctx)
		if span == nil {
			t.Error("expected span in returned context")
		}
	}
}
