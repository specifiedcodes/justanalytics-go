// Package instrumentation provides database/sql wrappers for automatic
// distributed tracing with JustAnalytics.
package instrumentation

import (
	"context"
	"database/sql"
	"time"

	justanalytics "github.com/justanalyticsapp/justanalytics-go"
)

// WrappedDB wraps a *sql.DB to automatically create spans for database operations.
// All query methods create child spans attached to the context's active span.
type WrappedDB struct {
	db   *sql.DB
	name string // database name or DSN identifier for span naming
}

// WrapDB wraps a *sql.DB with automatic span creation for queries.
//
// The name parameter is used in span operation names (e.g., "db.query mydb").
// Pass the database name or a short identifier.
//
//	db, _ := sql.Open("postgres", dsn)
//	wdb := instrumentation.WrapDB(db, "mydb")
//	rows, err := wdb.QueryContext(ctx, "SELECT * FROM users WHERE id = $1", id)
func WrapDB(db *sql.DB, name string) *WrappedDB {
	if name == "" {
		name = "sql"
	}
	return &WrappedDB{db: db, name: name}
}

// DB returns the underlying *sql.DB.
func (w *WrappedDB) DB() *sql.DB {
	return w.db
}

// QueryContext executes a query that returns rows, creating a span for the operation.
func (w *WrappedDB) QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	ctx, span := justanalytics.StartSpan(ctx, "db.query "+w.name,
		justanalytics.WithSpanKind(justanalytics.SpanKindClient),
		justanalytics.WithAttributes(map[string]interface{}{
			"db.system":    "sql",
			"db.name":      w.name,
			"db.statement": truncateQuery(query),
			"db.operation":  "query",
		}),
	)

	start := time.Now()
	rows, err := w.db.QueryContext(ctx, query, args...)
	elapsed := time.Since(start)

	span.SetAttribute("db.duration_ms", elapsed.Milliseconds())
	if err != nil {
		span.SetStatus(justanalytics.SpanStatusError, err.Error())
	} else {
		span.SetStatus(justanalytics.SpanStatusOK, "")
	}
	span.End()
	justanalytics.EndSpan(span)

	return rows, err
}

// QueryRowContext executes a query expected to return at most one row, creating a span.
func (w *WrappedDB) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	ctx, span := justanalytics.StartSpan(ctx, "db.query "+w.name,
		justanalytics.WithSpanKind(justanalytics.SpanKindClient),
		justanalytics.WithAttributes(map[string]interface{}{
			"db.system":    "sql",
			"db.name":      w.name,
			"db.statement": truncateQuery(query),
			"db.operation":  "queryRow",
		}),
	)

	start := time.Now()
	row := w.db.QueryRowContext(ctx, query, args...)
	elapsed := time.Since(start)

	span.SetAttribute("db.duration_ms", elapsed.Milliseconds())
	span.SetStatus(justanalytics.SpanStatusOK, "")
	span.End()
	justanalytics.EndSpan(span)

	return row
}

// ExecContext executes a query without returning rows, creating a span.
func (w *WrappedDB) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	ctx, span := justanalytics.StartSpan(ctx, "db.exec "+w.name,
		justanalytics.WithSpanKind(justanalytics.SpanKindClient),
		justanalytics.WithAttributes(map[string]interface{}{
			"db.system":    "sql",
			"db.name":      w.name,
			"db.statement": truncateQuery(query),
			"db.operation":  "exec",
		}),
	)

	start := time.Now()
	result, err := w.db.ExecContext(ctx, query, args...)
	elapsed := time.Since(start)

	span.SetAttribute("db.duration_ms", elapsed.Milliseconds())
	if err != nil {
		span.SetStatus(justanalytics.SpanStatusError, err.Error())
	} else {
		span.SetStatus(justanalytics.SpanStatusOK, "")
		if ra, raErr := result.RowsAffected(); raErr == nil {
			span.SetAttribute("db.rows_affected", ra)
		}
	}
	span.End()
	justanalytics.EndSpan(span)

	return result, err
}

// PrepareContext creates a prepared statement, creating a span.
func (w *WrappedDB) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	ctx, span := justanalytics.StartSpan(ctx, "db.prepare "+w.name,
		justanalytics.WithSpanKind(justanalytics.SpanKindClient),
		justanalytics.WithAttributes(map[string]interface{}{
			"db.system":    "sql",
			"db.name":      w.name,
			"db.statement": truncateQuery(query),
			"db.operation":  "prepare",
		}),
	)

	stmt, err := w.db.PrepareContext(ctx, query)

	if err != nil {
		span.SetStatus(justanalytics.SpanStatusError, err.Error())
	} else {
		span.SetStatus(justanalytics.SpanStatusOK, "")
	}
	span.End()
	justanalytics.EndSpan(span)

	return stmt, err
}

// BeginTx starts a transaction, creating a span.
func (w *WrappedDB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	ctx, span := justanalytics.StartSpan(ctx, "db.begin "+w.name,
		justanalytics.WithSpanKind(justanalytics.SpanKindClient),
		justanalytics.WithAttributes(map[string]interface{}{
			"db.system":   "sql",
			"db.name":     w.name,
			"db.operation": "begin",
		}),
	)

	tx, err := w.db.BeginTx(ctx, opts)

	if err != nil {
		span.SetStatus(justanalytics.SpanStatusError, err.Error())
	} else {
		span.SetStatus(justanalytics.SpanStatusOK, "")
	}
	span.End()
	justanalytics.EndSpan(span)

	return tx, err
}

// PingContext verifies the database connection, creating a span.
func (w *WrappedDB) PingContext(ctx context.Context) error {
	ctx, span := justanalytics.StartSpan(ctx, "db.ping "+w.name,
		justanalytics.WithSpanKind(justanalytics.SpanKindClient),
		justanalytics.WithAttributes(map[string]interface{}{
			"db.system":   "sql",
			"db.name":     w.name,
			"db.operation": "ping",
		}),
	)

	err := w.db.PingContext(ctx)

	if err != nil {
		span.SetStatus(justanalytics.SpanStatusError, err.Error())
	} else {
		span.SetStatus(justanalytics.SpanStatusOK, "")
	}
	span.End()
	justanalytics.EndSpan(span)

	return err
}

// Close closes the database, creating a span.
func (w *WrappedDB) Close() error {
	return w.db.Close()
}

// Stats returns database statistics.
func (w *WrappedDB) Stats() sql.DBStats {
	return w.db.Stats()
}

// truncateQuery limits query length to avoid oversized span attributes.
func truncateQuery(query string) string {
	const maxLen = 2048
	if len(query) > maxLen {
		return query[:maxLen] + "..."
	}
	return query
}
