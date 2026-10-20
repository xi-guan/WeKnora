package database

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	sqlite3migrate "github.com/golang-migrate/migrate/v4/database/sqlite3"
)

// the fork's own tables are versioned apart from upstream's, so neither sequence renumbers the other after a sync
const forkMigrationsTable = "fork_schema_migrations"

// RunForkMigrations applies migrations/fork after upstream's migrations, with the same DSN and options.
func RunForkMigrations(dsn string, opts MigrationOptions) error {
	path := "file://migrations/fork/versioned"
	if strings.HasPrefix(dsn, "sqlite3://") {
		path = "file://migrations/fork/sqlite"
	}

	var m *migrate.Migrate
	var err error
	if opts.SQLiteDBPath != "" {
		sqlDB, openErr := sql.Open("sqlite3", opts.SQLiteDBPath)
		if openErr != nil {
			return fmt.Errorf("open sqlite db for fork migrations: %w", openErr)
		}
		driver, driverErr := sqlite3migrate.WithInstance(sqlDB, &sqlite3migrate.Config{MigrationsTable: forkMigrationsTable})
		if driverErr != nil {
			sqlDB.Close()
			return fmt.Errorf("create sqlite3 driver for fork migrations: %w", driverErr)
		}
		m, err = migrate.NewWithDatabaseInstance(path, "sqlite3", driver)
	} else {
		m, err = migrate.New(path, withMigrationsTable(dsn))
	}
	if err != nil {
		return fmt.Errorf("create fork migrate instance: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("run fork migrations: %w", err)
	}
	return nil
}

func withMigrationsTable(dsn string) string {
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + "x-migrations-table=" + forkMigrationsTable
}
