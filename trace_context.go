package justanalytics

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

var (
	traceIDRegex = regexp.MustCompile(`^[0-9a-f]{32}$`)
	spanIDRegex  = regexp.MustCompile(`^[0-9a-f]{16}$`)
	flagsRegex   = regexp.MustCompile(`^[0-9a-f]{2}$`)
	zeroTraceID  = strings.Repeat("0", 32)
	zeroSpanID   = strings.Repeat("0", 16)
)

// TraceparentData holds the parsed components of a W3C traceparent header.
type TraceparentData struct {
	// Version is the traceparent version, always "00".
	Version string
	// TraceID is a 32-character lowercase hex trace identifier.
	TraceID string
	// ParentSpanID is a 16-character lowercase hex span identifier.
	ParentSpanID string
	// TraceFlags is a 2-character hex flags field. "01" means sampled.
	TraceFlags string
}

// ParseTraceparent parses a W3C traceparent header string.
//
// Format: "00-{traceId}-{spanId}-{flags}"
//
// Returns nil for invalid or malformed headers.
func ParseTraceparent(header string) *TraceparentData {
	if header == "" {
		return nil
	}

	parts := strings.Split(header, "-")
	if len(parts) != 4 {
		return nil
	}

	version, traceID, parentSpanID, traceFlags := parts[0], parts[1], parts[2], parts[3]

	// Only version "00" supported
	if version != "00" {
		return nil
	}

	// Validate traceId: 32 hex chars, not all zeros
	if !traceIDRegex.MatchString(traceID) || traceID == zeroTraceID {
		return nil
	}

	// Validate parentSpanId: 16 hex chars, not all zeros
	if !spanIDRegex.MatchString(parentSpanID) || parentSpanID == zeroSpanID {
		return nil
	}

	// Validate traceFlags: 2 hex chars
	if !flagsRegex.MatchString(traceFlags) {
		return nil
	}

	return &TraceparentData{
		Version:      version,
		TraceID:      traceID,
		ParentSpanID: parentSpanID,
		TraceFlags:   traceFlags,
	}
}

// SerializeTraceparent produces a W3C traceparent header string.
//
// Format: "00-{traceId}-{spanId}-{flags}"
func SerializeTraceparent(traceID, spanID string, sampled bool) string {
	flags := "00"
	if sampled {
		flags = "01"
	}
	return fmt.Sprintf("00-%s-%s-%s", traceID, spanID, flags)
}

// GenerateTraceID generates a 32-character lowercase hex trace ID (128-bit).
func GenerateTraceID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// GenerateSpanID generates a 16-character lowercase hex span ID (64-bit).
func GenerateSpanID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// generateEventID generates a 24-character lowercase hex event ID (96-bit).
func generateEventID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
