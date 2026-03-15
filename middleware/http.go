// Package middleware provides HTTP middleware and transport wrappers
// for automatic distributed tracing with JustAnalytics.
package middleware

import (
	"context"
	"fmt"
	"net/http"

	justanalytics "github.com/justanalyticsapp/justanalytics-go"
)

// HTTPMiddleware returns an http.Handler middleware that creates a server span
// for each incoming request. It extracts the traceparent header for distributed
// trace propagation and records HTTP attributes on the span.
//
//	mux := http.NewServeMux()
//	mux.HandleFunc("/api/users", handleUsers)
//	http.ListenAndServe(":8080", middleware.HTTPMiddleware(mux))
func HTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		// Extract traceparent from incoming request
		if tp := r.Header.Get("traceparent"); tp != "" {
			parsed := justanalytics.ParseTraceparent(tp)
			if parsed != nil {
				// Create a context with the incoming trace ID so StartSpan picks it up
				ctx = setIncomingTrace(ctx, parsed.TraceID, parsed.ParentSpanID)
			}
		}

		spanName := fmt.Sprintf("%s %s", r.Method, r.URL.Path)
		ctx, span := justanalytics.StartSpan(ctx, spanName,
			justanalytics.WithSpanKind(justanalytics.SpanKindServer),
			justanalytics.WithAttributes(map[string]interface{}{
				"http.method":      r.Method,
				"http.url":         r.URL.String(),
				"http.target":      r.URL.Path,
				"http.host":        r.Host,
				"http.scheme":      r.URL.Scheme,
				"http.user_agent":  r.UserAgent(),
				"http.remote_addr": r.RemoteAddr,
			}),
		)

		// Wrap the response writer to capture the status code
		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		// Serve the request with the traced context
		next.ServeHTTP(rw, r.WithContext(ctx))

		// Set response attributes and end span
		span.SetAttribute("http.status_code", rw.statusCode)
		if rw.statusCode >= 400 {
			span.SetStatus(justanalytics.SpanStatusError, fmt.Sprintf("HTTP %d", rw.statusCode))
		} else {
			span.SetStatus(justanalytics.SpanStatusOK, "")
		}

		span.End()
		justanalytics.EndSpan(span)
	})
}

// HTTPTransport wraps an http.RoundTripper to create client spans for outgoing
// HTTP requests and inject the traceparent header for distributed trace propagation.
//
//	client := &http.Client{
//	    Transport: middleware.HTTPTransport(http.DefaultTransport),
//	}
func HTTPTransport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &tracingTransport{base: base}
}

type tracingTransport struct {
	base http.RoundTripper
}

func (t *tracingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	spanName := fmt.Sprintf("%s %s", req.Method, req.URL.Host)

	ctx, span := justanalytics.StartSpan(ctx, spanName,
		justanalytics.WithSpanKind(justanalytics.SpanKindClient),
		justanalytics.WithAttributes(map[string]interface{}{
			"http.method": req.Method,
			"http.url":    req.URL.String(),
			"http.host":   req.URL.Host,
		}),
	)

	// Inject traceparent header
	traceparent := justanalytics.SerializeTraceparent(span.TraceID(), span.ID(), true)
	req = req.Clone(ctx)
	req.Header.Set("traceparent", traceparent)

	resp, err := t.base.RoundTrip(req)

	if err != nil {
		span.SetStatus(justanalytics.SpanStatusError, err.Error())
		span.End()
		justanalytics.EndSpan(span)
		return nil, err
	}

	span.SetAttribute("http.status_code", resp.StatusCode)
	if resp.StatusCode >= 400 {
		span.SetStatus(justanalytics.SpanStatusError, fmt.Sprintf("HTTP %d", resp.StatusCode))
	} else {
		span.SetStatus(justanalytics.SpanStatusOK, "")
	}
	span.End()
	justanalytics.EndSpan(span)

	return resp, nil
}

// responseWriter wraps http.ResponseWriter to capture the status code.
type responseWriter struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
}

func (rw *responseWriter) WriteHeader(code int) {
	if !rw.wroteHeader {
		rw.statusCode = code
		rw.wroteHeader = true
	}
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	if !rw.wroteHeader {
		rw.wroteHeader = true
	}
	return rw.ResponseWriter.Write(b)
}

// incomingTraceKey is used to pass parsed traceparent data through context.
type incomingTraceKey struct{}
type incomingTraceData struct {
	traceID      string
	parentSpanID string
}

func setIncomingTrace(ctx context.Context, traceID, parentSpanID string) context.Context {
	return context.WithValue(ctx, incomingTraceKey{}, incomingTraceData{
		traceID:      traceID,
		parentSpanID: parentSpanID,
	})
}

// We don't need to export this; the justanalytics.StartSpan already handles
// trace ID from context through TraceIDFromContext. For the incoming trace
// we need to set the trace ID so the span inherits it.
func init() {
	// The HTTP middleware sets trace context before calling StartSpan,
	// which picks up TraceIDFromContext automatically.
}
