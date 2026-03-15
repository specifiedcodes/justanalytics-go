package justanalytics

import "time"

// Options configures the JustAnalytics SDK.
type Options struct {
	// SiteID is the site identifier from the JustAnalytics dashboard (required).
	SiteID string
	// APIKey is the API key for authentication, format: ja_sk_... (required).
	APIKey string
	// ServiceName identifies this service, e.g. "api-server" (required).
	ServiceName string
	// Environment is the deployment environment, e.g. "production", "staging".
	Environment string
	// Release is the version/release string, e.g. "1.2.3" or a git SHA.
	Release string
	// ServerURL is the base URL of the JustAnalytics server.
	// Defaults to https://justanalytics.up.railway.app
	ServerURL string
	// Debug enables debug logging to stderr.
	Debug bool
	// Enabled controls whether the SDK is active. Defaults to true.
	// When false, all methods are no-ops.
	Enabled *bool
	// FlushInterval is the time between periodic flushes. Defaults to 2 seconds.
	FlushInterval time.Duration
	// MaxBatchSize is the maximum number of items per batch before immediate flush.
	// Defaults to 100.
	MaxBatchSize int
}

// SpanOption configures a span created via StartSpan.
type SpanOption func(*spanConfig)

type spanConfig struct {
	kind       SpanKind
	attributes map[string]interface{}
}

// WithSpanKind sets the span kind.
func WithSpanKind(kind SpanKind) SpanOption {
	return func(c *spanConfig) {
		c.kind = kind
	}
}

// WithAttributes sets initial attributes on the span.
func WithAttributes(attrs map[string]interface{}) SpanOption {
	return func(c *spanConfig) {
		c.attributes = attrs
	}
}

// CaptureOption configures error/message capture.
type CaptureOption func(*captureConfig)

type captureConfig struct {
	tags        map[string]string
	extra       map[string]interface{}
	user        *UserInfo
	level       ErrorLevel
	fingerprint []string
}

// WithTags attaches tags to the captured error/message.
func WithTags(tags map[string]string) CaptureOption {
	return func(c *captureConfig) {
		c.tags = tags
	}
}

// WithExtra attaches arbitrary extra data to the captured error/message.
func WithExtra(extra map[string]interface{}) CaptureOption {
	return func(c *captureConfig) {
		c.extra = extra
	}
}

// WithUser overrides the user context for this capture.
func WithUser(user UserInfo) CaptureOption {
	return func(c *captureConfig) {
		c.user = &user
	}
}

// WithLevel sets the severity level for this capture.
func WithLevel(level ErrorLevel) CaptureOption {
	return func(c *captureConfig) {
		c.level = level
	}
}

// WithFingerprint sets a custom fingerprint for error grouping.
func WithFingerprint(fp []string) CaptureOption {
	return func(c *captureConfig) {
		c.fingerprint = fp
	}
}

func applyCaptureOptions(opts []CaptureOption) captureConfig {
	cfg := captureConfig{
		level: ErrorLevelError,
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	return cfg
}
