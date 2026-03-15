package middleware

import (
	"fmt"
	"net/http"

	justanalytics "github.com/justanalyticsapp/justanalytics-go"
)

// GinContext is a minimal interface matching the gin.Context methods we need.
// This avoids importing the gin package as a dependency.
type GinContext interface {
	Request() *http.Request
	SetRequest(*http.Request)
	Writer() GinResponseWriter
	FullPath() string
	Next()
}

// GinResponseWriter is a minimal interface for the gin response writer.
type GinResponseWriter interface {
	http.ResponseWriter
	Status() int
}

// ginContextAdapter wraps a real gin.Context to implement GinContext.
// Users don't interact with this directly; the middleware function casts.
type ginContextAdapter struct {
	ctx interface{}
}

// GinMiddleware returns a Gin-compatible middleware function.
//
// It creates a server span for each request and extracts the route pattern
// from Gin's context for the span name.
//
// Usage:
//
//	r := gin.Default()
//	r.Use(func(c *gin.Context) {
//	    middleware.GinHandler(c)
//	})
//
// Since we cannot import gin without adding a dependency, this function
// accepts an interface. For convenience, use GinMiddlewareFunc which
// returns a func(c *gin.Context) compatible type.
//
// For direct Gin integration, use the pattern:
//
//	r.Use(func(c *gin.Context) {
//	    ctx := c.Request.Context()
//	    if tp := c.GetHeader("traceparent"); tp != "" {
//	        if parsed := justanalytics.ParseTraceparent(tp); parsed != nil {
//	            ctx = setIncomingTrace(ctx, parsed.TraceID, parsed.ParentSpanID)
//	        }
//	    }
//	    spanName := fmt.Sprintf("%s %s", c.Request.Method, c.FullPath())
//	    ctx, span := justanalytics.StartSpan(ctx, spanName,
//	        justanalytics.WithSpanKind(justanalytics.SpanKindServer),
//	    )
//	    c.Request = c.Request.WithContext(ctx)
//	    c.Next()
//	    span.SetAttribute("http.status_code", c.Writer.Status())
//	    span.End()
//	    justanalytics.EndSpan(span)
//	})
func GinMiddleware() interface{} {
	// Return a function that matches gin.HandlerFunc signature.
	// This is func(*gin.Context), represented as interface{} to avoid the import.
	type ginHandlerFunc = func(ginCtx interface{ // minimal gin.Context
		Request() *http.Request
		SetRequest(*http.Request)
		GetHeader(string) string
		FullPath() string
		Next()
		Writer() interface{ Status() int }
	})

	// Since we can't import gin, we provide a handler factory that works
	// via the standard http.Handler pattern. Users should use the provided
	// code snippet above for direct Gin integration.
	return nil
}

// GinHandler is a helper that creates a traced handler for Gin.
// It accepts *gin.Context through an interface to avoid the gin dependency.
//
// This function is intended to be called within a Gin middleware:
//
//	r.Use(func(c *gin.Context) {
//	    middleware.GinHandler(c.Request, c.Writer, c.FullPath(), c.Next)
//	})
func GinHandler(r *http.Request, w http.ResponseWriter, fullPath string, next func()) {
	ctx := r.Context()

	// Extract traceparent
	if tp := r.Header.Get("traceparent"); tp != "" {
		if parsed := justanalytics.ParseTraceparent(tp); parsed != nil {
			ctx = setIncomingTrace(ctx, parsed.TraceID, parsed.ParentSpanID)
		}
	}

	spanName := fmt.Sprintf("%s %s", r.Method, fullPath)
	if fullPath == "" {
		spanName = fmt.Sprintf("%s %s", r.Method, r.URL.Path)
	}

	ctx, span := justanalytics.StartSpan(ctx, spanName,
		justanalytics.WithSpanKind(justanalytics.SpanKindServer),
		justanalytics.WithAttributes(map[string]interface{}{
			"http.method":      r.Method,
			"http.url":         r.URL.String(),
			"http.target":      r.URL.Path,
			"http.host":        r.Host,
			"http.route":       fullPath,
			"http.user_agent":  r.UserAgent(),
			"http.remote_addr": r.RemoteAddr,
		}),
	)

	// Update request context - the caller should set this back on gin.Context
	*r = *r.WithContext(ctx)

	next()

	// Try to get status from response writer
	if rw, ok := w.(interface{ Status() int }); ok {
		statusCode := rw.Status()
		span.SetAttribute("http.status_code", statusCode)
		if statusCode >= 400 {
			span.SetStatus(justanalytics.SpanStatusError, fmt.Sprintf("HTTP %d", statusCode))
		} else {
			span.SetStatus(justanalytics.SpanStatusOK, "")
		}
	}

	span.End()
	justanalytics.EndSpan(span)
}
