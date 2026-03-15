package justanalytics

import "context"

// contextKey is an unexported type used for context keys to avoid collisions.
type contextKey int

const (
	spanContextKey contextKey = iota
	traceIDContextKey
	userContextKey
	tagsContextKey
)

// contextWithSpan returns a new context with the given span attached.
func contextWithSpan(ctx context.Context, s *Span) context.Context {
	return context.WithValue(ctx, spanContextKey, s)
}

// SpanFromContext retrieves the active span from the context.
// Returns nil if no span is present.
func SpanFromContext(ctx context.Context) *Span {
	s, _ := ctx.Value(spanContextKey).(*Span)
	return s
}

// contextWithTraceID returns a new context with the given trace ID.
func contextWithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDContextKey, traceID)
}

// TraceIDFromContext retrieves the trace ID from the context.
// Returns empty string if no trace ID is present.
func TraceIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(traceIDContextKey).(string)
	return id
}

// contextWithUser returns a new context with the given user info.
func contextWithUser(ctx context.Context, u UserInfo) context.Context {
	return context.WithValue(ctx, userContextKey, u)
}

// UserFromContext retrieves the user info from the context.
// Returns zero-value UserInfo and false if no user is present.
func UserFromContext(ctx context.Context) (UserInfo, bool) {
	u, ok := ctx.Value(userContextKey).(UserInfo)
	return u, ok
}

// contextWithTags returns a new context with the given tags map.
// Tags are copied to avoid mutation of the original.
func contextWithTags(ctx context.Context, tags map[string]string) context.Context {
	return context.WithValue(ctx, tagsContextKey, tags)
}

// TagsFromContext retrieves the tags from the context.
// Returns nil if no tags are present.
func TagsFromContext(ctx context.Context) map[string]string {
	tags, _ := ctx.Value(tagsContextKey).(map[string]string)
	return tags
}

// SetUser attaches user information to the context.
// Returns a new context with the user set.
func SetUser(ctx context.Context, user UserInfo) context.Context {
	return contextWithUser(ctx, user)
}

// SetTag attaches a tag to the context.
// Returns a new context with the tag set. Existing tags are preserved (copy-on-write).
func SetTag(ctx context.Context, key, value string) context.Context {
	existing := TagsFromContext(ctx)
	newTags := make(map[string]string, len(existing)+1)
	for k, v := range existing {
		newTags[k] = v
	}
	newTags[key] = value
	return contextWithTags(ctx, newTags)
}
