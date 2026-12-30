package postgres

import (
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"cashcache/internal/store/sqlstore"
	"cashcache/migrations"
)

// Store aliases the shared dialect-aware sqlstore.Store for PostgreSQL.
type Store = sqlstore.Store

// Open connects to PostgreSQL via pgx/v5, runs goose postgres migrations, and returns the Store.
func Open(databaseURL string) (*Store, error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(4)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("set goose postgres dialect: %w", err)
	}
	if err := goose.Up(db, "postgres"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("run postgres migrations: %w", err)
	}

	return sqlstore.New(sqlstore.DialectPostgres, db, db), nil
}
