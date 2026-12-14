// Package store owns the workshop's SQLite connection and sqlc queries.
// IDs are local to each table. Timestamps are Unix microseconds.
package store

import (
	"context"
	"database/sql"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/XSAM/otelsql"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
	_ "modernc.org/sqlite" // Register the SQLite database/sql driver.
)

// Open opens an existing database. Atlas owns creation and migrations.
func Open(path string, tp trace.TracerProvider) (*sql.DB, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// Take the write lock before reading checkout eligibility. A concurrent
	// checkout then waits and sees the committed loan, even in another process.
	dsn := url.URL{
		Scheme:   "file",
		Path:     path,
		RawQuery: "mode=rw&_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)",
	}
	return otelsql.Open("sqlite", dsn.String(),
		otelsql.WithTracerProvider(tp),
		otelsql.WithAttributes(semconv.DBSystemNameSQLite),
		otelsql.WithSpanOptions(otelsql.SpanOptions{
			OmitRows:             true,
			OmitConnResetSession: true,
		}),
		otelsql.WithSpanNameFormatter(querySpanName),
	)
}

// sqlc prefixes each statement with "-- name: Method :cardinality".
func querySpanName(_ context.Context, method otelsql.Method, query string) string {
	if comment, ok := strings.CutPrefix(query, "-- name: "); ok {
		name, _, _ := strings.Cut(comment, " ")
		return "sqlite " + name
	}
	return string(method)
}

// Store adds atomic lending operations to the generated query methods.
type Store struct {
	*Queries
	pool *sql.DB
}

// NewStore binds queries and transactions to the same connection pool.
func NewStore(pool *sql.DB) *Store {
	return &Store{Queries: New(pool), pool: pool}
}
