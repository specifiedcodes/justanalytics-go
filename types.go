// Package justanalytics provides a Go SDK for the JustAnalytics observability platform.
//
// It captures distributed traces, errors, logs, and infrastructure metrics
// and sends them to JustAnalytics' ingestion API endpoints.
//
// # Quick Start
//
//	justanalytics.Init(justanalytics.Options{
//	    SiteID:      "site_abc123",
//	    APIKey:      "ja_sk_your_api_key",
//	    ServiceName: "api-server",
//	    Environment: "production",
//	})
//	defer justanalytics.Close()
package justanalytics

// Version is the SDK version string sent in the User-Agent header.
const Version = "0.1.0"

// SpanKind describes the relationship between a span and its parent/child.
type SpanKind string

const (
	// SpanKindClient indicates a span covering the client side of an RPC or HTTP call.
	SpanKindClient SpanKind = "client"
	// SpanKindServer indicates a span covering the server side of an RPC or HTTP call.
	SpanKindServer SpanKind = "server"
	// SpanKindProducer indicates a span for a message producer.
	SpanKindProducer SpanKind = "producer"
	// SpanKindConsumer indicates a span for a message consumer.
	SpanKindConsumer SpanKind = "consumer"
	// SpanKindInternal indicates an internal operation (default).
	SpanKindInternal SpanKind = "internal"
)

// SpanStatus represents the outcome of a span.
type SpanStatus string

const (
	// SpanStatusOK indicates the operation completed successfully.
	SpanStatusOK SpanStatus = "ok"
	// SpanStatusError indicates the operation ended with an error.
	SpanStatusError SpanStatus = "error"
	// SpanStatusUnset indicates the status has not been set.
	SpanStatusUnset SpanStatus = "unset"
)

// ErrorLevel represents the severity of an error event.
type ErrorLevel string

const (
	ErrorLevelDebug   ErrorLevel = "debug"
	ErrorLevelInfo    ErrorLevel = "info"
	ErrorLevelWarning ErrorLevel = "warning"
	ErrorLevelError   ErrorLevel = "error"
	ErrorLevelFatal   ErrorLevel = "fatal"
)

// UserInfo holds user identification data attached to spans and error events.
type UserInfo struct {
	ID       string `json:"id,omitempty"`
	Email    string `json:"email,omitempty"`
	Username string `json:"username,omitempty"`
}

// SpanEvent is a timestamped annotation on a span.
type SpanEvent struct {
	Name       string                 `json:"name"`
	Timestamp  string                 `json:"timestamp"`
	Attributes map[string]interface{} `json:"attributes,omitempty"`
}

// spanPayload is the JSON payload sent to POST /api/ingest/spans.
type spanPayload struct {
	ID            string                 `json:"id"`
	TraceID       string                 `json:"traceId"`
	ParentSpanID  *string                `json:"parentSpanId"`
	OperationName string                 `json:"operationName"`
	ServiceName   string                 `json:"serviceName"`
	Kind          SpanKind               `json:"kind"`
	StartTime     string                 `json:"startTime"`
	EndTime       *string                `json:"endTime"`
	Duration      *int64                 `json:"duration"`
	Status        SpanStatus             `json:"status"`
	StatusMessage *string                `json:"statusMessage"`
	Attributes    map[string]interface{} `json:"attributes"`
	Events        []SpanEvent            `json:"events"`
}

// errorPayload is the JSON payload sent to POST /api/ingest/errors.
type errorPayload struct {
	EventID   string `json:"eventId"`
	Timestamp string `json:"timestamp"`
	Error     struct {
		Message string  `json:"message"`
		Type    string  `json:"type"`
		Stack   *string `json:"stack"`
	} `json:"error"`
	Level     ErrorLevel `json:"level"`
	Mechanism struct {
		Type    string `json:"type"`
		Handled bool   `json:"handled"`
	} `json:"mechanism"`
	Context struct {
		ServiceName string  `json:"serviceName"`
		Environment *string `json:"environment"`
		Release     *string `json:"release"`
		Runtime     string  `json:"runtime"`
		GoVersion   string  `json:"goVersion"`
	} `json:"context"`
	Trace *struct {
		TraceID *string `json:"traceId"`
		SpanID  *string `json:"spanId"`
	} `json:"trace"`
	User        *UserInfo              `json:"user"`
	Tags        map[string]string      `json:"tags"`
	Extra       map[string]interface{} `json:"extra"`
	Fingerprint []string               `json:"fingerprint"`
}

// logPayload is the JSON payload sent to POST /api/ingest/logs.
type logPayload struct {
	Level       string                 `json:"level"`
	Message     string                 `json:"message"`
	Timestamp   string                 `json:"timestamp"`
	ServiceName string                 `json:"serviceName"`
	TraceID     *string                `json:"traceId"`
	SpanID      *string                `json:"spanId"`
	Attributes  map[string]interface{} `json:"attributes"`
}

// metricPayload is the JSON payload sent to POST /api/ingest/metrics.
type metricPayload struct {
	MetricName  string                 `json:"metricName"`
	Value       float64                `json:"value"`
	ServiceName string                 `json:"serviceName"`
	Timestamp   string                 `json:"timestamp"`
	Tags        map[string]interface{} `json:"tags"`
}
