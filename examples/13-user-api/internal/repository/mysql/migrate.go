package mysql

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
)

//go:embed migrations/*.up.sql migrations/*.down.sql
var migrationFiles embed.FS

type migration struct { version int64; name string; up, down string }

// Migrate applies pending migrations in ascending version order.
// MySQL DDL may implicitly commit; this runner records versions but does not
// claim that schema changes are transactionally reversible.
func Migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT NOT NULL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	) ENGINE=InnoDB`); err != nil { return fmt.Errorf("create migration ledger: %w", err) }

	migrations, err := loadMigrations()
	if err != nil { return err }
	for _, m := range migrations {
		var exists int
		err := db.QueryRowContext(ctx, "SELECT 1 FROM schema_migrations WHERE version = ?", m.version).Scan(&exists)
		if err == nil { continue }
		if !errors.Is(err, sql.ErrNoRows) { return fmt.Errorf("check migration %d: %w", m.version, err) }
		if _, err := db.ExecContext(ctx, m.up); err != nil { return fmt.Errorf("apply migration %d (%s): %w", m.version, m.name, err) }
		if _, err := db.ExecContext(ctx, "INSERT INTO schema_migrations(version, name) VALUES (?, ?)", m.version, m.name); err != nil {
			return fmt.Errorf("record migration %d after schema execution: %w; inspect schema before retrying because MySQL DDL may already be committed", m.version, err)
		}
	}
	return nil
}

// RollbackLast applies the latest down migration, then removes its ledger row.
// Use only in a disposable development/test database: down migrations may drop data.
func RollbackLast(ctx context.Context, db *sql.DB) error {
	migrations, err := loadMigrations()
	if err != nil { return err }
	var version int64
	err = db.QueryRowContext(ctx, "SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1").Scan(&version)
	if errors.Is(err, sql.ErrNoRows) { return nil }
	if err != nil { return fmt.Errorf("read latest migration: %w", err) }
	for _, m := range migrations {
		if m.version != version { continue }
		if _, err := db.ExecContext(ctx, m.down); err != nil { return fmt.Errorf("rollback migration %d: %w", version, err) }
		if _, err := db.ExecContext(ctx, "DELETE FROM schema_migrations WHERE version = ?", version); err != nil { return fmt.Errorf("remove migration ledger row %d: %w", version, err) }
		return nil
	}
	return fmt.Errorf("database contains unknown migration version %d; refusing rollback", version)
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.Glob(migrationFiles, "migrations/*.up.sql")
	if err != nil { return nil, fmt.Errorf("list migrations: %w", err) }
	out := make([]migration, 0, len(entries))
	seen := map[int64]bool{}
	for _, path := range entries {
		base := strings.TrimSuffix(strings.TrimPrefix(path, "migrations/"), ".up.sql")
		parts := strings.SplitN(base, "_", 2)
		if len(parts) != 2 { return nil, fmt.Errorf("invalid migration filename %q", path) }
		version, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || version <= 0 || seen[version] { return nil, fmt.Errorf("invalid or duplicate migration version in %q", path) }
		seen[version] = true
		up, err := migrationFiles.ReadFile(path); if err != nil { return nil, err }
		down, err := migrationFiles.ReadFile("migrations/" + base + ".down.sql"); if err != nil { return nil, fmt.Errorf("missing down migration for %s: %w", path, err) }
		out = append(out, migration{version:version, name:parts[1], up:string(up), down:string(down)})
	}
	sort.Slice(out, func(i,j int) bool { return out[i].version < out[j].version })
	return out, nil
}
