package justanalytics

import (
	"testing"
	"time"
)

func TestNewSpan(t *testing.T) {
	traceID := GenerateTraceID()
	s := newSpan("test-op", "test-service", SpanKindServer, traceID, "", nil)

	if s.ID() == "" {
		t.Error("expected non-empty span ID")
	}
	if len(s.ID()) != 16 {
		t.Errorf("span ID length = %d, want 16", len(s.ID()))
	}
	if s.TraceID() != traceID {
		t.Errorf("traceID = %q, want %q", s.TraceID(), traceID)
	}
	if s.ParentSpanID() != "" {
		t.Errorf("parentSpanID = %q, want empty", s.ParentSpanID())
	}
	if s.OperationName() != "test-op" {
		t.Errorf("operationName = %q", s.OperationName())
	}
	if s.IsEnded() {
		t.Error("span should not be ended initially")
	}
}

func TestSpan_WithParent(t *testing.T) {
	traceID := GenerateTraceID()
	parentID := GenerateSpanID()
	s := newSpan("child-op", "svc", SpanKindInternal, traceID, parentID, nil)

	if s.ParentSpanID() != parentID {
		t.Errorf("parentSpanID = %q, want %q", s.ParentSpanID(), parentID)
	}
}

func TestSpan_SetAttribute(t *testing.T) {
	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
	s.SetAttribute("key", "value")
	s.SetAttribute("count", 42)

	payload := s.toPayload()
	if payload.Attributes["key"] != "value" {
		t.Errorf("attribute key = %v", payload.Attributes["key"])
	}
	if payload.Attributes["count"] != 42 {
		t.Errorf("attribute count = %v", payload.Attributes["count"])
	}
}

func TestSpan_SetAttributes(t *testing.T) {
	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
	s.SetAttributes(map[string]interface{}{
		"a": 1,
		"b": "two",
	})

	payload := s.toPayload()
	if payload.Attributes["a"] != 1 {
		t.Errorf("attribute a = %v", payload.Attributes["a"])
	}
	if payload.Attributes["b"] != "two" {
		t.Errorf("attribute b = %v", payload.Attributes["b"])
	}
}

func TestSpan_SetStatus(t *testing.T) {
	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
	s.SetStatus(SpanStatusError, "something failed")

	payload := s.toPayload()
	if payload.Status != SpanStatusError {
		t.Errorf("status = %q", payload.Status)
	}
	if payload.StatusMessage == nil || *payload.StatusMessage != "something failed" {
		t.Error("statusMessage not set correctly")
	}
}

func TestSpan_AddEvent(t *testing.T) {
	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
	s.AddEvent("cache.miss", map[string]interface{}{"key": "user:123"})
	s.AddEvent("retry", nil)

	payload := s.toPayload()
	if len(payload.Events) != 2 {
		t.Fatalf("events count = %d, want 2", len(payload.Events))
	}
	if payload.Events[0].Name != "cache.miss" {
		t.Errorf("event[0].name = %q", payload.Events[0].Name)
	}
	if payload.Events[0].Attributes["key"] != "user:123" {
		t.Errorf("event[0].attributes = %v", payload.Events[0].Attributes)
	}
	if payload.Events[1].Name != "retry" {
		t.Errorf("event[1].name = %q", payload.Events[1].Name)
	}
}

func TestSpan_End(t *testing.T) {
	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)

	// Small delay to ensure non-zero duration
	time.Sleep(time.Millisecond)

	s.End()

	if !s.IsEnded() {
		t.Error("span should be ended")
	}

	payload := s.toPayload()
	if payload.EndTime == nil {
		t.Error("endTime should not be nil")
	}
	if payload.Duration == nil {
		t.Error("duration should not be nil")
	}
	if *payload.Duration < 0 {
		t.Errorf("duration = %d, should be >= 0", *payload.Duration)
	}
}

func TestSpan_End_Idempotent(t *testing.T) {
	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
	s.End()
	firstPayload := s.toPayload()

	time.Sleep(time.Millisecond)
	s.End() // should be no-op
	secondPayload := s.toPayload()

	if *firstPayload.Duration != *secondPayload.Duration {
		t.Error("second End() should not change duration")
	}
}

func TestSpan_NoOpAfterEnd(t *testing.T) {
	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
	s.End()

	// These should all be no-ops
	s.SetAttribute("key", "value")
	s.SetStatus(SpanStatusError, "failed")
	s.AddEvent("event", nil)
	s.UpdateOperationName("new-name")

	payload := s.toPayload()
	if _, ok := payload.Attributes["key"]; ok {
		t.Error("SetAttribute after End should be no-op")
	}
	if payload.Status != SpanStatusUnset {
		t.Error("SetStatus after End should be no-op")
	}
	if len(payload.Events) != 0 {
		t.Error("AddEvent after End should be no-op")
	}
	if payload.OperationName != "op" {
		t.Error("UpdateOperationName after End should be no-op")
	}
}

func TestSpan_UpdateOperationName(t *testing.T) {
	s := newSpan("original", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
	s.UpdateOperationName("updated")

	if s.OperationName() != "updated" {
		t.Errorf("operationName = %q, want %q", s.OperationName(), "updated")
	}
}

func TestSpan_ToPayload(t *testing.T) {
	traceID := GenerateTraceID()
	parentID := GenerateSpanID()
	attrs := map[string]interface{}{"init": true}
	s := newSpan("test-op", "test-svc", SpanKindServer, traceID, parentID, attrs)
	s.SetAttribute("extra", "val")
	s.SetStatus(SpanStatusOK, "")
	s.End()

	p := s.toPayload()

	if p.ID != s.ID() {
		t.Errorf("payload ID mismatch")
	}
	if p.TraceID != traceID {
		t.Errorf("payload traceID mismatch")
	}
	if p.ParentSpanID == nil || *p.ParentSpanID != parentID {
		t.Error("payload parentSpanID mismatch")
	}
	if p.OperationName != "test-op" {
		t.Errorf("payload operationName = %q", p.OperationName)
	}
	if p.ServiceName != "test-svc" {
		t.Errorf("payload serviceName = %q", p.ServiceName)
	}
	if p.Kind != SpanKindServer {
		t.Errorf("payload kind = %q", p.Kind)
	}
	if p.Status != SpanStatusOK {
		t.Errorf("payload status = %q", p.Status)
	}
	if p.Attributes["init"] != true {
		t.Error("initial attribute missing")
	}
	if p.Attributes["extra"] != "val" {
		t.Error("extra attribute missing")
	}
}

func TestSpan_ToPayload_NilParent(t *testing.T) {
	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", nil)
	s.End()

	p := s.toPayload()
	if p.ParentSpanID != nil {
		t.Error("parentSpanID should be nil for root span")
	}
}

func TestSpan_InitialAttributes(t *testing.T) {
	attrs := map[string]interface{}{"env": "prod"}
	s := newSpan("op", "svc", SpanKindInternal, GenerateTraceID(), "", attrs)

	// Original map should not be affected by span mutations
	s.SetAttribute("extra", "val")

	if _, ok := attrs["extra"]; ok {
		t.Error("original attrs map should not be mutated")
	}
}
