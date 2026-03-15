# justanalytics-go

Go SDK for the [JustAnalytics](https://justanalytics.up.railway.app) observability platform.

Captures distributed traces, errors, logs, and infrastructure metrics and sends them to JustAnalytics' ingestion API.

## Installation

```bash
go get github.com/justanalyticsapp/justanalytics-go
```

## Quick Start

```go
package main

import (
    "context"
    "log"
    "net/http"

    justanalytics "github.com/justanalyticsapp/justanalytics-go"
    "github.com/justanalyticsapp/justanalytics-go/middleware"
)

func main() {
    err := justanalytics.Init(justanalytics.Options{
        SiteID:      "site_abc123",
        APIKey:      "ja_sk_your_api_key",
        ServiceName: "api-server",
        Environment: "production",
        Release:     "1.0.0",
    })
    if err != nil {
        log.Fatal(err)
    }
    defer justanalytics.Close()

    mux := http.NewServeMux()
    mux.HandleFunc("/api/users", handleUsers)

    // Wrap with tracing middleware
    traced := middleware.HTTPMiddleware(mux)
    http.ListenAndServe(":8080", traced)
}

func handleUsers(w http.ResponseWriter, r *http.Request) {
    ctx := r.Context()

    // Create a child span
    ctx, span := justanalytics.StartSpan(ctx, "fetch-users",
        justanalytics.WithSpanKind(justanalytics.SpanKindClient),
    )
    defer span.End()

    span.SetAttribute("user.count", 42)

    w.Write([]byte("OK"))
}
```

## API

### Initialization

```go
justanalytics.Init(justanalytics.Options{
    SiteID:      "site_abc123",       // Required
    APIKey:      "ja_sk_...",         // Required
    ServiceName: "api-server",        // Required
    Environment: "production",        // Optional
    Release:     "1.2.3",            // Optional
    Debug:       false,              // Optional: enable debug logging
})
defer justanalytics.Close()
```

### Distributed Tracing

```go
// Create a span
ctx, span := justanalytics.StartSpan(ctx, "operation-name",
    justanalytics.WithSpanKind(justanalytics.SpanKindServer),
    justanalytics.WithAttributes(map[string]interface{}{"key": "value"}),
)
defer span.End()

// Set attributes
span.SetAttribute("http.status_code", 200)

// Add events
span.AddEvent("cache.miss", map[string]interface{}{"key": "user:123"})

// Set status
span.SetStatus(justanalytics.SpanStatusOK, "")
```

### Error Tracking

```go
// Capture an exception
eventID := justanalytics.CaptureException(ctx, err,
    justanalytics.WithTags(map[string]string{"module": "payments"}),
    justanalytics.WithExtra(map[string]interface{}{"orderId": "123"}),
)

// Capture a message
justanalytics.CaptureMessage(ctx, "Rate limit exceeded",
    justanalytics.ErrorLevelWarning,
)
```

### Context Propagation

```go
// Set user context
ctx = justanalytics.SetUser(ctx, justanalytics.UserInfo{
    ID:    "user-123",
    Email: "alice@example.com",
})

// Set tags
ctx = justanalytics.SetTag(ctx, "tenant", "acme")
```

### Logging

```go
justanalytics.RecordLog(ctx, "info", "User logged in",
    map[string]interface{}{"userId": "u123"},
)
```

### Metrics

```go
justanalytics.RecordMetric("custom.queue_size", 42,
    map[string]interface{}{"queue": "emails"},
)
```

## Middleware

### net/http

```go
handler := middleware.HTTPMiddleware(yourHandler)
```

### Outgoing HTTP Requests

```go
client := &http.Client{
    Transport: middleware.HTTPTransport(http.DefaultTransport),
}
```

### Gin

```go
r := gin.Default()
r.Use(func(c *gin.Context) {
    middleware.GinHandler(c.Request, c.Writer, c.FullPath(), c.Next)
})
```

### Echo

```go
e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
    return func(c echo.Context) error {
        r := c.Request()
        ctx, _, cleanup := middleware.EchoHandler(r, c.Path())
        c.SetRequest(r.WithContext(ctx.(context.Context)))
        err := next(c)
        cleanup(c.Response().Status, err)
        return err
    }
})
```

### Chi

```go
r := chi.NewRouter()
r.Use(middleware.ChiMiddleware)
```

## Database Instrumentation

```go
import "github.com/justanalyticsapp/justanalytics-go/instrumentation"

db, _ := sql.Open("postgres", dsn)
wdb := instrumentation.WrapDB(db, "mydb")

rows, err := wdb.QueryContext(ctx, "SELECT * FROM users WHERE id = $1", id)
```

## Wire Protocol

The SDK sends data to these endpoints:

| Endpoint | Data |
|---|---|
| `POST /api/ingest/spans` | Trace spans (batched) |
| `POST /api/ingest/errors` | Error events |
| `POST /api/ingest/logs` | Log entries (batched) |
| `POST /api/ingest/metrics` | Infrastructure metrics (batched) |

Headers:
- `Authorization: Bearer ja_sk_...`
- `Content-Type: application/json`
- `X-Site-ID: <siteId>`
- `User-Agent: justanalytics-go/0.1.0`
