// Package justanalytics provides a Go SDK for the JustAnalytics observability platform.
//
// It captures distributed traces, errors, logs, and infrastructure metrics
// and sends them to JustAnalytics' ingestion API endpoints.
//
// # Quick Start
//
//	import "github.com/justanalyticsapp/justanalytics-go"
//
//	func main() {
//	    err := justanalytics.Init(justanalytics.Options{
//	        SiteID:      "site_abc123",
//	        APIKey:      "ja_sk_your_api_key",
//	        ServiceName: "api-server",
//	        Environment: "production",
//	    })
//	    if err != nil {
//	        log.Fatal(err)
//	    }
//	    defer justanalytics.Close()
//
//	    ctx, span := justanalytics.StartSpan(context.Background(), "main")
//	    defer span.End()
//	    // ... your application code
//	}
package justanalytics

import (
	"context"
	"os"
	"time"
)

// globalClient is the singleton client used by package-level functions.
var globalClient = NewClient()

// Init initializes the global JustAnalytics SDK client.
//
// Must be called before any other SDK function. Returns an error if
// required fields (SiteID, APIKey, ServiceName) are missing or if
// Init has already been called.
func Init(opts Options) error {
	return globalClient.Init(opts)
}

// IsInitialized returns whether the global SDK client has been initialized.
func IsInitialized() bool {
	return globalClient.IsInitialized()
}

// StartSpan creates a new span and returns a context carrying the span.
//
// The caller must call span.End() when the operation completes. If the
// context already carries a span, the new span becomes its child.
//
//	ctx, span := justanalytics.StartSpan(ctx, "handle-request",
//	    justanalytics.WithSpanKind(justanalytics.SpanKindServer),
//	)
//	defer span.End()
func StartSpan(ctx context.Context, name string, opts ...SpanOption) (context.Context, *Span) {
	return globalClient.StartSpan(ctx, name, opts...)
}

// EndSpan ends the span and enqueues it for transport to the server.
func EndSpan(span *Span) {
	globalClient.EndSpan(span)
}

// CaptureException captures an error and sends it to JustAnalytics.
//
// Automatically attaches trace context, user, and tags from ctx.
// Returns a unique event ID for correlation.
//
//	eventID := justanalytics.CaptureException(ctx, err,
//	    justanalytics.WithTags(map[string]string{"module": "payments"}),
//	)
func CaptureException(ctx context.Context, err error, opts ...CaptureOption) string {
	return globalClient.CaptureException(ctx, err, opts...)
}

// CaptureMessage captures a message event and sends it to JustAnalytics.
//
// Returns a unique event ID for correlation.
//
//	justanalytics.CaptureMessage(ctx, "User exceeded rate limit", justanalytics.ErrorLevelWarning)
func CaptureMessage(ctx context.Context, message string, level ErrorLevel, opts ...CaptureOption) string {
	return globalClient.CaptureMessage(ctx, message, level, opts...)
}

// RecordMetric records a custom infrastructure metric.
//
//	justanalytics.RecordMetric("custom.queue_size", 42, map[string]interface{}{"queue": "emails"})
func RecordMetric(metricName string, value float64, tags map[string]interface{}) {
	globalClient.mu.RLock()
	initialized := globalClient.initialized
	enabled := globalClient.enabled
	serviceName := globalClient.serviceName
	environment := globalClient.environment
	t := globalClient.transport
	globalClient.mu.RUnlock()

	if !initialized || !enabled || t == nil {
		return
	}

	hostname, _ := os.Hostname()
	allTags := map[string]interface{}{
		"hostname": hostname,
	}
	if environment != "" {
		allTags["environment"] = environment
	}
	for k, v := range tags {
		allTags[k] = v
	}

	t.enqueueMetric(metricPayload{
		MetricName:  metricName,
		Value:       value,
		ServiceName: serviceName,
		Timestamp:   time.Now().UTC().Format(time.RFC3339Nano),
		Tags:        allTags,
	})
}

// RecordLog records a structured log entry.
//
//	justanalytics.RecordLog(ctx, "info", "User logged in", map[string]interface{}{"userId": "u123"})
func RecordLog(ctx context.Context, level, message string, attrs map[string]interface{}) {
	globalClient.mu.RLock()
	initialized := globalClient.initialized
	enabled := globalClient.enabled
	serviceName := globalClient.serviceName
	t := globalClient.transport
	globalClient.mu.RUnlock()

	if !initialized || !enabled || t == nil {
		return
	}

	p := logPayload{
		Level:       level,
		Message:     message,
		Timestamp:   time.Now().UTC().Format(time.RFC3339Nano),
		ServiceName: serviceName,
		Attributes:  attrs,
	}

	if span := SpanFromContext(ctx); span != nil {
		traceID := span.TraceID()
		spanID := span.ID()
		p.TraceID = &traceID
		p.SpanID = &spanID
	}

	t.enqueueLog(p)
}

// Flush sends all pending data to the server immediately.
//
// Use this in serverless environments or before process exit.
func Flush() {
	globalClient.Flush()
}

// Close shuts down the SDK gracefully.
//
// Flushes remaining data and stops the background sender goroutine.
// Must be called before process exit, typically via defer.
func Close() {
	globalClient.Close()
}
