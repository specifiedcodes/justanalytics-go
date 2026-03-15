package justanalytics

import (
	"strings"
	"testing"
)

func TestParseTraceparent_Valid(t *testing.T) {
	header := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	data := ParseTraceparent(header)
	if data == nil {
		t.Fatal("expected non-nil result")
	}
	if data.Version != "00" {
		t.Errorf("version = %q, want %q", data.Version, "00")
	}
	if data.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("traceID = %q", data.TraceID)
	}
	if data.ParentSpanID != "00f067aa0ba902b7" {
		t.Errorf("parentSpanID = %q", data.ParentSpanID)
	}
	if data.TraceFlags != "01" {
		t.Errorf("traceFlags = %q", data.TraceFlags)
	}
}

func TestParseTraceparent_NotSampled(t *testing.T) {
	header := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00"
	data := ParseTraceparent(header)
	if data == nil {
		t.Fatal("expected non-nil result")
	}
	if data.TraceFlags != "00" {
		t.Errorf("traceFlags = %q, want %q", data.TraceFlags, "00")
	}
}

func TestParseTraceparent_Empty(t *testing.T) {
	if ParseTraceparent("") != nil {
		t.Error("expected nil for empty string")
	}
}

func TestParseTraceparent_WrongParts(t *testing.T) {
	if ParseTraceparent("00-abc-def") != nil {
		t.Error("expected nil for 3-part string")
	}
	if ParseTraceparent("00-a-b-c-d") != nil {
		t.Error("expected nil for 5-part string")
	}
}

func TestParseTraceparent_WrongVersion(t *testing.T) {
	if ParseTraceparent("01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01") != nil {
		t.Error("expected nil for version 01")
	}
}

func TestParseTraceparent_InvalidTraceID(t *testing.T) {
	// Too short
	if ParseTraceparent("00-4bf92f-00f067aa0ba902b7-01") != nil {
		t.Error("expected nil for short traceID")
	}
	// All zeros
	if ParseTraceparent("00-00000000000000000000000000000000-00f067aa0ba902b7-01") != nil {
		t.Error("expected nil for all-zero traceID")
	}
	// Uppercase hex
	if ParseTraceparent("00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01") != nil {
		t.Error("expected nil for uppercase traceID")
	}
}

func TestParseTraceparent_InvalidSpanID(t *testing.T) {
	// Too short
	if ParseTraceparent("00-4bf92f3577b34da6a3ce929d0e0e4736-00f067-01") != nil {
		t.Error("expected nil for short spanID")
	}
	// All zeros
	if ParseTraceparent("00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01") != nil {
		t.Error("expected nil for all-zero spanID")
	}
}

func TestParseTraceparent_InvalidFlags(t *testing.T) {
	if ParseTraceparent("00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-ZZ") != nil {
		t.Error("expected nil for invalid flags")
	}
}

func TestSerializeTraceparent(t *testing.T) {
	result := SerializeTraceparent("4bf92f3577b34da6a3ce929d0e0e4736", "00f067aa0ba902b7", true)
	expected := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	if result != expected {
		t.Errorf("got %q, want %q", result, expected)
	}
}

func TestSerializeTraceparent_NotSampled(t *testing.T) {
	result := SerializeTraceparent("4bf92f3577b34da6a3ce929d0e0e4736", "00f067aa0ba902b7", false)
	expected := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00"
	if result != expected {
		t.Errorf("got %q, want %q", result, expected)
	}
}

func TestSerializeTraceparent_Roundtrip(t *testing.T) {
	original := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	parsed := ParseTraceparent(original)
	if parsed == nil {
		t.Fatal("parse failed")
	}
	result := SerializeTraceparent(parsed.TraceID, parsed.ParentSpanID, parsed.TraceFlags == "01")
	if result != original {
		t.Errorf("roundtrip failed: got %q, want %q", result, original)
	}
}

func TestGenerateTraceID(t *testing.T) {
	id := GenerateTraceID()
	if len(id) != 32 {
		t.Errorf("traceID length = %d, want 32", len(id))
	}
	if !traceIDRegex.MatchString(id) {
		t.Errorf("traceID %q does not match hex pattern", id)
	}
	if id == strings.Repeat("0", 32) {
		t.Error("traceID should not be all zeros")
	}

	// Uniqueness
	id2 := GenerateTraceID()
	if id == id2 {
		t.Error("two generated trace IDs should not be equal")
	}
}

func TestGenerateSpanID(t *testing.T) {
	id := GenerateSpanID()
	if len(id) != 16 {
		t.Errorf("spanID length = %d, want 16", len(id))
	}
	if !spanIDRegex.MatchString(id) {
		t.Errorf("spanID %q does not match hex pattern", id)
	}

	// Uniqueness
	id2 := GenerateSpanID()
	if id == id2 {
		t.Error("two generated span IDs should not be equal")
	}
}

func TestGenerateEventID(t *testing.T) {
	id := generateEventID()
	if len(id) != 24 {
		t.Errorf("eventID length = %d, want 24", len(id))
	}
}
