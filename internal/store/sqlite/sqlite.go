package sqlite

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"

	"cashcache/internal/store/sqlstore"
	"cashcache/migrations"
)

// Store aliases the shared dialect-aware sqlstore.Store for SQLite.
type Store = sqlstore.Store

// Open initializes SQLite (pure Go WAL mode with split read/write pools), runs goose migrations, and returns the Store.
func Open(databaseURL string) (*Store, error) {
	dbPath := strings.TrimPrefix(databaseURL, "sqlite://")
	dbPath = strings.TrimPrefix(dbPath, "file:")
	if dbPath == "" {
		dbPath = "cashcache.db"
	}

	sep := "?"
	if strings.Contains(dbPath, "?") {
		sep = "&"
	}
	dsn := dbPath + sep + "_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=cache_size(-16000)&_pragma=temp_store(MEMORY)&_pragma=mmap_size(67108864)"

	writeDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite write pool: %w", err)
	}
	writeDB.SetMaxOpenConns(1)
	writeDB.SetMaxIdleConns(1)

	readDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		_ = writeDB.Close()
		return nil, fmt.Errorf("open sqlite read pool: %w", err)
	}
	readDB.SetMaxOpenConns(4)
	readDB.SetMaxIdleConns(4)

	if err := writeDB.Ping(); err != nil {
		_ = readDB.Close()
		_ = writeDB.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		_ = readDB.Close()
		_ = writeDB.Close()
		return nil, fmt.Errorf("set goose dialect: %w", err)
	}
	if err := goose.Up(writeDB, "sqlite"); err != nil {
		_ = readDB.Close()
		_ = writeDB.Close()
		return nil, fmt.Errorf("run sqlite migrations: %w", err)
	}

	return sqlstore.New(sqlstore.DialectSQLite, writeDB, readDB), nil
}
