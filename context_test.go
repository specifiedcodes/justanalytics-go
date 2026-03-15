package justanalytics

import (
	"context"
	"testing"
)

func TestSpanContext(t *testing.T) {
	ctx := context.Background()

	// No span initially
	if s := SpanFromContext(ctx); s != nil {
		t.Error("expected nil span from empty context")
	}

	// Set a span
	span := newSpan("test-op", "test-service", SpanKindInternal, GenerateTraceID(), "", nil)
	ctx = contextWithSpan(ctx, span)

	got := SpanFromContext(ctx)
	if got == nil {
		t.Fatal("expected non-nil span")
	}
	if got.ID() != span.ID() {
		t.Errorf("span ID = %q, want %q", got.ID(), span.ID())
	}
}

func TestTraceIDContext(t *testing.T) {
	ctx := context.Background()

	if TraceIDFromContext(ctx) != "" {
		t.Error("expected empty trace ID from empty context")
	}

	traceID := GenerateTraceID()
	ctx = contextWithTraceID(ctx, traceID)

	if got := TraceIDFromContext(ctx); got != traceID {
		t.Errorf("traceID = %q, want %q", got, traceID)
	}
}

func TestUserContext(t *testing.T) {
	ctx := context.Background()

	if _, ok := UserFromContext(ctx); ok {
		t.Error("expected no user from empty context")
	}

	user := UserInfo{ID: "u123", Email: "test@example.com", Username: "testuser"}
	ctx = SetUser(ctx, user)

	got, ok := UserFromContext(ctx)
	if !ok {
		t.Fatal("expected user to be present")
	}
	if got.ID != "u123" {
		t.Errorf("user.ID = %q, want %q", got.ID, "u123")
	}
	if got.Email != "test@example.com" {
		t.Errorf("user.Email = %q", got.Email)
	}
}

func TestTagsContext(t *testing.T) {
	ctx := context.Background()

	if tags := TagsFromContext(ctx); tags != nil {
		t.Error("expected nil tags from empty context")
	}

	ctx = SetTag(ctx, "env", "production")
	ctx = SetTag(ctx, "region", "us-east-1")

	tags := TagsFromContext(ctx)
	if tags == nil {
		t.Fatal("expected non-nil tags")
	}
	if tags["env"] != "production" {
		t.Errorf("tags[env] = %q", tags["env"])
	}
	if tags["region"] != "us-east-1" {
		t.Errorf("tags[region] = %q", tags["region"])
	}
}

func TestSetTag_CopyOnWrite(t *testing.T) {
	ctx := context.Background()
	ctx = SetTag(ctx, "key1", "value1")

	// Create a child context with a new tag
	child := SetTag(ctx, "key2", "value2")

	// Parent should not have key2
	parentTags := TagsFromContext(ctx)
	if _, ok := parentTags["key2"]; ok {
		t.Error("parent context should not have key2 (copy-on-write)")
	}

	// Child should have both
	childTags := TagsFromContext(child)
	if childTags["key1"] != "value1" {
		t.Error("child should inherit key1")
	}
	if childTags["key2"] != "value2" {
		t.Error("child should have key2")
	}
}

func TestSetTag_Override(t *testing.T) {
	ctx := context.Background()
	ctx = SetTag(ctx, "key", "original")
	ctx = SetTag(ctx, "key", "updated")

	tags := TagsFromContext(ctx)
	if tags["key"] != "updated" {
		t.Errorf("tags[key] = %q, want %q", tags["key"], "updated")
	}
}
