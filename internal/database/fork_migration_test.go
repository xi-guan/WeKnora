package database

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// the fork's tables have their own version table, so upstream's next migration number never collides with ours
func TestForkMigrationsRunBesideUpstream(t *testing.T) {
	repoRoot := sqliteRepoRoot(t)
	chdirAndRestore(t, repoRoot)

	dbPath := filepath.Join(t.TempDir(), "fork.db")
	opts := MigrationOptions{SQLiteDBPath: dbPath}
	require.NoError(t, RunMigrationsWithOptions("sqlite3://unused", opts))
	require.NoError(t, RunForkMigrations("sqlite3://unused", opts))
	require.NoError(t, RunForkMigrations("sqlite3://unused", opts), "a restart must find nothing to do")

	db := openSQLiteDB(t, dbPath)
	version, dirty := sqliteMigrationState(t, db)
	require.Equal(t, expectedSQLiteMigrationVersion, version)
	require.False(t, dirty)

	var forkVersion int
	var forkDirty bool
	require.NoError(t, db.QueryRow("SELECT version, dirty FROM "+forkMigrationsTable).Scan(&forkVersion, &forkDirty))
	require.Equal(t, 1, forkVersion)
	require.False(t, forkDirty)
	require.True(t, sqliteTableExists(t, db, "answer_feedbacks"))
	require.True(t, sqliteIndexExists(t, db, "idx_answer_feedbacks_message"))
}

func TestWithMigrationsTable(t *testing.T) {
	require.Equal(t, "postgres://h/db?sslmode=disable&x-migrations-table=fork_schema_migrations",
		withMigrationsTable("postgres://h/db?sslmode=disable"))
	require.Equal(t, "sqlite3://data/w.db?x-migrations-table=fork_schema_migrations",
		withMigrationsTable("sqlite3://data/w.db"))
}
