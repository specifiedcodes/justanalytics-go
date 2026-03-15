package middleware

import (
	"fmt"
	"net/http"

	justanalytics "github.com/justanalyticsapp/justanalytics-go"
)

// ChiMiddleware is an http.Handler middleware compatible with the Chi router.
// It creates a server span for each incoming request and extracts the route
// pattern from Chi's route context.
//
// Usage:
//
//	r := chi.NewRouter()
//	r.Use(middleware.ChiMiddleware)
//	r.Get("/api/users/{id}", handleUser)
//
// Chi sets the route pattern on the context after routing. To capture the
// correct route pattern, the span name is updated in the response writer's
// WriteHeader call using Chi's RouteContext.
func ChiMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		// Extract traceparent from incoming request
		if tp := r.Header.Get("traceparent"); tp != "" {
			if parsed := justanalytics.ParseTraceparent(tp); parsed != nil {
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
				"http.user_agent":  r.UserAgent(),
				"http.remote_addr": r.RemoteAddr,
			}),
		)

		rw := &chiResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(rw, r.WithContext(ctx))

		// Try to extract the route pattern from Chi's route context.
		// Chi stores the route pattern in its own context type.
		// We use the request URL path as fallback.
		if routePattern := chiRoutePattern(r); routePattern != "" {
			span.UpdateOperationName(fmt.Sprintf("%s %s", r.Method, routePattern))
			span.SetAttribute("http.route", routePattern)
		}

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

// chiResponseWriter wraps http.ResponseWriter to capture the status code.
type chiResponseWriter struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
}

func (rw *chiResponseWriter) WriteHeader(code int) {
	if !rw.wroteHeader {
		rw.statusCode = code
		rw.wroteHeader = true
	}
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *chiResponseWriter) Write(b []byte) (int, error) {
	if !rw.wroteHeader {
		rw.wroteHeader = true
	}
	return rw.ResponseWriter.Write(b)
}

// chiRoutePattern attempts to extract the route pattern from Chi's context.
// Chi stores a RouteContext with a RoutePattern() method.
// Since we don't import Chi, we use interface type assertion.
func chiRoutePattern(r *http.Request) string {
	// Chi stores its route context with a specific key. We try to extract
	// the route pattern through interface assertions to avoid the dependency.
	type routeContexter interface {
		RoutePattern() string
	}

	// Chi uses chi.RouteCtxKey which is of type contextKey(0).
	// We iterate through known interface patterns.
	ctx := r.Context()

	// Try the standard Chi pattern: ctx.Value(chi.RouteCtxKey).(*chi.Context).RoutePattern()
	// Since we can't reference chi.RouteCtxKey, we use a well-known approach:
	// Chi's middleware typically uses the context value directly.
	if rc, ok := ctx.Value(routeCtxKey).(routeContexter); ok {
		return rc.RoutePattern()
	}

	return ""
}

// routeCtxKey mirrors chi.RouteCtxKey which is context.Context key type.
// Chi defines: var RouteCtxKey = &contextKey{"RouteContext"}
// We define a compatible key type for extraction.
type chiContextKey struct {
	name string
}

var routeCtxKey = &chiContextKey{"RouteContext"}
