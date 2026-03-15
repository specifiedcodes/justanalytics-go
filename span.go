package justanalytics

import (
	"sync"
	"time"
)

// Span represents a single timed operation within a distributed trace.
//
// Spans are created by StartSpan and ended by calling End().
// All methods are safe for concurrent use.
type Span struct {
	id            string
	traceID       string
	parentSpanID  string
	operationName string
	serviceName   string
	kind          SpanKind
	startTime     time.Time

	mu            sync.Mutex
	endTime       *time.Time
	duration      *int64
	status        SpanStatus
	statusMessage string
	attributes    map[string]interface{}
	events        []SpanEvent
	ended         bool
}

// newSpan creates a new span with the given parameters.
func newSpan(operationName, serviceName string, kind SpanKind, traceID, parentSpanID string, attrs map[string]interface{}) *Span {
	a := make(map[string]interface{})
	for k, v := range attrs {
		a[k] = v
	}
	return &Span{
		id:            GenerateSpanID(),
		traceID:       traceID,
		parentSpanID:  parentSpanID,
		operationName: operationName,
		serviceName:   serviceName,
		kind:          kind,
		startTime:     time.Now(),
		status:        SpanStatusUnset,
		attributes:    a,
		events:        make([]SpanEvent, 0),
	}
}

// ID returns the span's unique 16-character hex identifier.
func (s *Span) ID() string {
	return s.id
}

// TraceID returns the span's trace identifier.
func (s *Span) TraceID() string {
	return s.traceID
}

// ParentSpanID returns the parent span's ID, or empty string for root spans.
func (s *Span) ParentSpanID() string {
	return s.parentSpanID
}

// OperationName returns the span's operation name.
func (s *Span) OperationName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.operationName
}

// SetAttribute sets a single attribute on the span.
// No-op if the span has already ended.
func (s *Span) SetAttribute(key string, value interface{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	s.attributes[key] = value
}

// SetAttributes sets multiple attributes on the span.
// No-op if the span has already ended.
func (s *Span) SetAttributes(attrs map[string]interface{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	for k, v := range attrs {
		s.attributes[k] = v
	}
}

// SetStatus sets the span's status and optional status message.
// No-op if the span has already ended.
func (s *Span) SetStatus(status SpanStatus, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	s.status = status
	s.statusMessage = message
}

// AddEvent adds a timestamped event to the span.
// No-op if the span has already ended.
func (s *Span) AddEvent(name string, attrs map[string]interface{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	ev := SpanEvent{
		Name:      name,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if len(attrs) > 0 {
		ev.Attributes = attrs
	}
	s.events = append(s.events, ev)
}

// UpdateOperationName updates the span's operation name.
// No-op if the span has already ended.
func (s *Span) UpdateOperationName(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	s.operationName = name
}

// End marks the span as ended and calculates its duration.
// Calling End() multiple times is idempotent.
func (s *Span) End() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	s.ended = true
	now := time.Now()
	s.endTime = &now
	d := now.Sub(s.startTime).Milliseconds()
	s.duration = &d
}

// IsEnded returns whether the span has been ended.
func (s *Span) IsEnded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ended
}

// toPayload serializes the span to the JSON format expected by POST /api/ingest/spans.
func (s *Span) toPayload() spanPayload {
	s.mu.Lock()
	defer s.mu.Unlock()

	p := spanPayload{
		ID:            s.id,
		TraceID:       s.traceID,
		OperationName: s.operationName,
		ServiceName:   s.serviceName,
		Kind:          s.kind,
		StartTime:     s.startTime.UTC().Format(time.RFC3339Nano),
		Status:        s.status,
		Attributes:    copyMap(s.attributes),
		Events:        make([]SpanEvent, len(s.events)),
	}

	if s.parentSpanID != "" {
		pid := s.parentSpanID
		p.ParentSpanID = &pid
	}

	if s.endTime != nil {
		et := s.endTime.UTC().Format(time.RFC3339Nano)
		p.EndTime = &et
	}

	p.Duration = s.duration

	if s.statusMessage != "" {
		sm := s.statusMessage
		p.StatusMessage = &sm
	}

	copy(p.Events, s.events)

	return p
}

func copyMap(m map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
