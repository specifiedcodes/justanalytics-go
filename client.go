package justanalytics

import (
	"context"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync"
	"time"
)

const defaultServerURL = "https://justanalytics.up.railway.app"

// Client is the core JustAnalytics SDK client.
// It manages configuration, span creation, error capture, and transport.
//
// Use the package-level functions (Init, StartSpan, etc.) which operate
// on a global singleton client, or create a Client directly for testing.
type Client struct {
	mu          sync.RWMutex
	initialized bool
	enabled     bool
	serviceName string
	environment string
	release     string
	debug       bool
	transport   *batchTransport
}

// NewClient creates a new uninitialized Client.
func NewClient() *Client {
	return &Client{}
}

// Init initializes the client with the given options.
//
// Must be called before any other method. Subsequent calls return an error.
func (c *Client) Init(opts Options) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.initialized {
		if c.debug {
			log.Println("[JustAnalytics] Warning: Init() already called. Ignoring.")
		}
		return fmt.Errorf("justanalytics: already initialized")
	}

	if opts.SiteID == "" {
		return fmt.Errorf("justanalytics: SiteID is required")
	}
	if opts.APIKey == "" {
		return fmt.Errorf("justanalytics: APIKey is required")
	}
	if opts.ServiceName == "" {
		return fmt.Errorf("justanalytics: ServiceName is required")
	}

	c.serviceName = opts.ServiceName
	c.environment = opts.Environment
	c.release = opts.Release
	c.debug = opts.Debug

	if opts.Enabled != nil {
		c.enabled = *opts.Enabled
	} else {
		c.enabled = true
	}

	serverURL := opts.ServerURL
	if serverURL == "" {
		serverURL = os.Getenv("JUSTANALYTICS_URL")
	}
	if serverURL == "" {
		serverURL = defaultServerURL
	}

	flushInterval := opts.FlushInterval
	if flushInterval <= 0 {
		flushInterval = 2 * time.Second
	}

	maxBatchSize := opts.MaxBatchSize
	if maxBatchSize <= 0 {
		maxBatchSize = 100
	}

	if c.debug {
		keyPrefix := opts.APIKey
		if len(keyPrefix) > 10 {
			keyPrefix = keyPrefix[:10]
		}
		log.Printf("[JustAnalytics] Initializing SDK: service=%s, server=%s, apiKey=%s..., enabled=%v\n",
			opts.ServiceName, serverURL, keyPrefix, c.enabled)
	}

	if c.enabled {
		c.transport = newBatchTransport(transportConfig{
			serverURL:     serverURL,
			apiKey:        opts.APIKey,
			siteID:        opts.SiteID,
			debug:         c.debug,
			flushInterval: flushInterval,
			maxBatchSize:  maxBatchSize,
		})
	}

	c.initialized = true
	return nil
}

// IsInitialized returns whether Init has been called successfully.
func (c *Client) IsInitialized() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.initialized
}

// StartSpan creates a new span and returns a context with the span attached.
//
// The caller must call span.End() when the operation completes.
// Nested StartSpan calls automatically establish parent-child relationships
// through context propagation.
//
//	ctx, span := client.StartSpan(ctx, "process-order", justanalytics.WithSpanKind(justanalytics.SpanKindServer))
//	defer span.End()
//	span.SetAttribute("order.id", "12345")
func (c *Client) StartSpan(ctx context.Context, name string, opts ...SpanOption) (context.Context, *Span) {
	c.mu.RLock()
	initialized := c.initialized
	enabled := c.enabled
	serviceName := c.serviceName
	environment := c.environment
	release := c.release
	c.mu.RUnlock()

	cfg := spanConfig{kind: SpanKindInternal}
	for _, opt := range opts {
		opt(&cfg)
	}

	// Determine parent from context
	var traceID, parentSpanID string
	if parent := SpanFromContext(ctx); parent != nil {
		traceID = parent.TraceID()
		parentSpanID = parent.ID()
	} else if tid := TraceIDFromContext(ctx); tid != "" {
		traceID = tid
	}

	if traceID == "" {
		traceID = GenerateTraceID()
	}

	// Merge context tags into initial attributes
	attrs := make(map[string]interface{})
	if ctxTags := TagsFromContext(ctx); ctxTags != nil {
		for k, v := range ctxTags {
			attrs[k] = v
		}
	}
	if environment != "" {
		attrs["environment"] = environment
	}
	if release != "" {
		attrs["release"] = release
	}
	if cfg.attributes != nil {
		for k, v := range cfg.attributes {
			attrs[k] = v
		}
	}

	span := newSpan(name, serviceName, cfg.kind, traceID, parentSpanID, attrs)

	// Store span and traceID in context
	ctx = contextWithSpan(ctx, span)
	ctx = contextWithTraceID(ctx, traceID)

	// If not initialized or disabled, return a span that won't be sent
	if !initialized || !enabled {
		return ctx, span
	}

	return ctx, span
}

// EndSpan ends the span and enqueues it for transport.
// This is a convenience method; you can also call span.End() directly
// and the span will be sent on the next flush.
func (c *Client) EndSpan(span *Span) {
	if span == nil {
		return
	}
	span.End()
	c.enqueueSpan(span)
}

// CaptureException captures an error and sends it to JustAnalytics.
//
// Automatically attaches the trace context, user, and tags from ctx.
// Returns a unique event ID for correlation.
func (c *Client) CaptureException(ctx context.Context, err error, opts ...CaptureOption) string {
	c.mu.RLock()
	initialized := c.initialized
	enabled := c.enabled
	serviceName := c.serviceName
	environment := c.environment
	release := c.release
	c.mu.RUnlock()

	if !initialized || !enabled || err == nil {
		return ""
	}

	cfg := applyCaptureOptions(opts)

	payload := c.buildErrorPayload(ctx, err.Error(), errorTypeName(err), errorStack(err),
		cfg, serviceName, environment, release, "manual", true)

	c.transport.enqueueError(payload)
	return payload.EventID
}

// CaptureMessage captures a message and sends it to JustAnalytics.
//
// Returns a unique event ID for correlation.
func (c *Client) CaptureMessage(ctx context.Context, message string, level ErrorLevel, opts ...CaptureOption) string {
	c.mu.RLock()
	initialized := c.initialized
	enabled := c.enabled
	serviceName := c.serviceName
	environment := c.environment
	release := c.release
	c.mu.RUnlock()

	if !initialized || !enabled {
		return ""
	}

	cfg := applyCaptureOptions(opts)
	if cfg.level == "" {
		cfg.level = level
	}

	payload := c.buildErrorPayload(ctx, message, "Message", nil,
		cfg, serviceName, environment, release, "manual", true)

	c.transport.enqueueError(payload)
	return payload.EventID
}

// Flush sends all pending data to the server immediately.
func (c *Client) Flush() {
	c.mu.RLock()
	t := c.transport
	c.mu.RUnlock()

	if t != nil {
		t.flush()
	}
}

// Close shuts down the SDK gracefully: flushes remaining data and stops the transport.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.initialized {
		return
	}

	if c.debug {
		log.Println("[JustAnalytics] Closing SDK...")
	}

	if c.transport != nil {
		c.transport.stop()
		c.transport = nil
	}

	c.initialized = false

	if c.debug {
		log.Println("[JustAnalytics] SDK closed.")
	}
}

// enqueueSpan serializes and enqueues a span for sending.
func (c *Client) enqueueSpan(span *Span) {
	c.mu.RLock()
	t := c.transport
	c.mu.RUnlock()

	if t == nil {
		return
	}
	t.enqueueSpan(span.toPayload())
}

// buildErrorPayload constructs the error payload with context information.
func (c *Client) buildErrorPayload(
	ctx context.Context,
	message, errType string,
	stack *string,
	cfg captureConfig,
	serviceName, environment, release string,
	mechanismType string,
	handled bool,
) errorPayload {
	p := errorPayload{
		EventID:   generateEventID(),
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Level:     cfg.level,
	}

	p.Error.Message = message
	p.Error.Type = errType
	p.Error.Stack = stack

	p.Mechanism.Type = mechanismType
	p.Mechanism.Handled = handled

	p.Context.ServiceName = serviceName
	p.Context.Runtime = "go"
	p.Context.GoVersion = runtime.Version()
	if environment != "" {
		p.Context.Environment = &environment
	}
	if release != "" {
		p.Context.Release = &release
	}

	// Attach trace context
	if span := SpanFromContext(ctx); span != nil {
		traceID := span.TraceID()
		spanID := span.ID()
		p.Trace = &struct {
			TraceID *string `json:"traceId"`
			SpanID  *string `json:"spanId"`
		}{
			TraceID: &traceID,
			SpanID:  &spanID,
		}
	}

	// Attach user
	if cfg.user != nil {
		p.User = cfg.user
	} else if u, ok := UserFromContext(ctx); ok {
		p.User = &u
	}

	// Merge context tags with option tags
	mergedTags := make(map[string]string)
	if ctxTags := TagsFromContext(ctx); ctxTags != nil {
		for k, v := range ctxTags {
			mergedTags[k] = v
		}
	}
	if cfg.tags != nil {
		for k, v := range cfg.tags {
			mergedTags[k] = v
		}
	}
	if len(mergedTags) > 0 {
		p.Tags = mergedTags
	}

	if cfg.extra != nil {
		p.Extra = cfg.extra
	}

	if cfg.fingerprint != nil {
		p.Fingerprint = cfg.fingerprint
	}

	return p
}

// errorTypeName extracts the type name from an error.
func errorTypeName(err error) string {
	if err == nil {
		return "Error"
	}
	return fmt.Sprintf("%T", err)
}

// errorStack attempts to extract a stack trace from the error.
func errorStack(err error) *string {
	if err == nil {
		return nil
	}
	// Build a basic stack trace from the current goroutine
	buf := make([]byte, 4096)
	n := runtime.Stack(buf, false)
	s := string(buf[:n])
	return &s
}
