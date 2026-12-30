package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"money/internal/store"
)

// Dialect selects SQL syntax differences between SQLite and PostgreSQL.
type Dialect string

const (
	DialectSQLite   Dialect = "sqlite"
	DialectPostgres Dialect = "postgres"
)

var _ store.Store = (*Store)(nil)

// Store implements store.Store for both SQLite and PostgreSQL using one shared query layer.
type Store struct {
	dialect Dialect
	writeDB *sql.DB
	readDB  *sql.DB
}

// New wraps already-migrated read/write database pools with the given SQL dialect.
func New(dialect Dialect, writeDB, readDB *sql.DB) *Store {
	return &Store{dialect: dialect, writeDB: writeDB, readDB: readDB}
}

func (s *Store) Engine() string { return string(s.dialect) }

func (s *Store) Close() error {
	if s.dialect == DialectSQLite {
		_, _ = s.writeDB.Exec("PRAGMA optimize")
	}
	errRead := s.readDB.Close()
	if s.writeDB == s.readDB {
		return errRead
	}
	errWrite := s.writeDB.Close()
	if errWrite != nil {
		return errWrite
	}
	return errRead
}

func (s *Store) Ping(ctx context.Context) error {
	return s.readDB.PingContext(ctx)
}

// BackupToFile writes an online snapshot of a SQLite database using VACUUM INTO.
func (s *Store) BackupToFile(ctx context.Context, destPath string) error {
	if s.dialect != DialectSQLite {
		return errors.New("in-app file backups are only supported for SQLite; use pg_dump for PostgreSQL")
	}
	_ = os.Remove(destPath)
	_, err := s.writeDB.ExecContext(ctx, `VACUUM INTO ?`, destPath)
	if err != nil {
		return fmt.Errorf("vacuum into backup file: %w", err)
	}
	return nil
}

func (s *Store) boolArg(v bool) any {
	if s.dialect == DialectPostgres {
		return v
	}
	if v {
		return 1
	}
	return 0
}

func (s *Store) rebind(query string) string {
	if s.dialect != DialectPostgres {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	inSingleQuote := false
	idx := 1
	for i := 0; i < len(query); i++ {
		ch := query[i]
		if ch == '\'' {
			inSingleQuote = !inSingleQuote
			b.WriteByte(ch)
			continue
		}
		if ch == '?' && !inSingleQuote {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(idx))
			idx++
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func (s *Store) dateDiffExpr(col string) string {
	if s.dialect == DialectPostgres {
		return fmt.Sprintf("ABS(%s::date - ?::date)", col)
	}
	return fmt.Sprintf("ABS(julianday(%s) - julianday(?))", col)
}

func (s *Store) insertIgnoreSuffix(insertStmt string) string {
	if s.dialect == DialectPostgres {
		return strings.Replace(insertStmt, "INSERT OR IGNORE INTO", "INSERT INTO", 1) + " ON CONFLICT DO NOTHING"
	}
	return insertStmt
}

func (s *Store) execWrite(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return s.writeDB.ExecContext(ctx, s.rebind(query), args...)
}

func (s *Store) queryRead(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return s.readDB.QueryContext(ctx, s.rebind(query), args...)
}

func (s *Store) queryRowRead(ctx context.Context, query string, args ...any) *sql.Row {
	return s.readDB.QueryRowContext(ctx, s.rebind(query), args...)
}

func (s *Store) txExec(ctx context.Context, tx *sql.Tx, query string, args ...any) (sql.Result, error) {
	return tx.ExecContext(ctx, s.rebind(query), args...)
}

func (s *Store) txQueryRow(ctx context.Context, tx *sql.Tx, query string, args ...any) *sql.Row {
	return tx.QueryRowContext(ctx, s.rebind(query), args...)
}

func (s *Store) txPrepare(ctx context.Context, tx *sql.Tx, query string) (*sql.Stmt, error) {
	return tx.PrepareContext(ctx, s.rebind(query))
}

func isUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") ||
		strings.Contains(msg, "PRIMARY KEY") ||
		strings.Contains(msg, "23505") ||
		strings.Contains(msg, "duplicate key value violates unique constraint")
}

// scanBool scans SQLite INTEGER (0/1) or PostgreSQL BOOLEAN into a Go bool.
type scanBool struct{ Val bool }

func (b *scanBool) Scan(src any) error {
	switch v := src.(type) {
	case bool:
		b.Val = v
	case int64:
		b.Val = v != 0
	case []byte:
		s := strings.ToLower(string(v))
		b.Val = s == "1" || s == "true" || s == "t"
	case string:
		s := strings.ToLower(v)
		b.Val = s == "1" || s == "true" || s == "t"
	case nil:
		b.Val = false
	default:
		return fmt.Errorf("cannot scan %T into bool", src)
	}
	return nil
}

// scanTime scans SQLite TEXT timestamps or PostgreSQL TIMESTAMPTZ into RFC3339 UTC string.
type scanTime struct{ Val string }

func (t *scanTime) Scan(src any) error {
	switch v := src.(type) {
	case time.Time:
		t.Val = v.UTC().Format(time.RFC3339)
	case string:
		t.Val = v
	case []byte:
		t.Val = string(v)
	case nil:
		t.Val = ""
	default:
		return fmt.Errorf("cannot scan %T into time string", src)
	}
	return nil
}

// scanNullTime scans nullable SQLite TEXT or PostgreSQL TIMESTAMPTZ into *string.
type scanNullTime struct{ Val *string }

func (t *scanNullTime) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		t.Val = nil
	case time.Time:
		s := v.UTC().Format(time.RFC3339)
		t.Val = &s
	case string:
		s := v
		t.Val = &s
	case []byte:
		s := string(v)
		t.Val = &s
	default:
		return fmt.Errorf("cannot scan %T into nullable time string", src)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}
