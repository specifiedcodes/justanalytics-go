package middleware

import (
	"fmt"
	"net/http"

	justanalytics "github.com/justanalyticsapp/justanalytics-go"
)

// EchoHandler is a helper that creates traced handling for the Echo framework.
// It avoids importing Echo by accepting primitive parameters.
//
// Usage within an Echo middleware:
//
//	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
//	    return func(c echo.Context) error {
//	        r := c.Request()
//	        ctx, span, cleanup := middleware.EchoHandler(r, c.Path())
//	        c.SetRequest(r.WithContext(ctx))
//	        err := next(c)
//	        cleanup(c.Response().Status, err)
//	        return err
//	    }
//	})
func EchoHandler(r *http.Request, routePath string) (ctx interface{}, span *justanalytics.Span, cleanup func(statusCode int, err error)) {
	reqCtx := r.Context()

	// Extract traceparent
	if tp := r.Header.Get("traceparent"); tp != "" {
		if parsed := justanalytics.ParseTraceparent(tp); parsed != nil {
			reqCtx = setIncomingTrace(reqCtx, parsed.TraceID, parsed.ParentSpanID)
		}
	}

	spanName := fmt.Sprintf("%s %s", r.Method, routePath)
	if routePath == "" {
		spanName = fmt.Sprintf("%s %s", r.Method, r.URL.Path)
	}

	newCtx, s := justanalytics.StartSpan(reqCtx, spanName,
		justanalytics.WithSpanKind(justanalytics.SpanKindServer),
		justanalytics.WithAttributes(map[string]interface{}{
			"http.method":      r.Method,
			"http.url":         r.URL.String(),
			"http.target":      r.URL.Path,
			"http.host":        r.Host,
			"http.route":       routePath,
			"http.user_agent":  r.UserAgent(),
			"http.remote_addr": r.RemoteAddr,
		}),
	)

	cleanup = func(statusCode int, err error) {
		s.SetAttribute("http.status_code", statusCode)
		if err != nil || statusCode >= 400 {
			errMsg := fmt.Sprintf("HTTP %d", statusCode)
			if err != nil {
				errMsg = err.Error()
			}
			s.SetStatus(justanalytics.SpanStatusError, errMsg)
		} else {
			s.SetStatus(justanalytics.SpanStatusOK, "")
		}
		s.End()
		justanalytics.EndSpan(s)
	}

	return newCtx, s, cleanup
}
