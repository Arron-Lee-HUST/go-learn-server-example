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

const migrationLockName = "example_user_api_schema_migrations"

// Migrate serializes schema changes with a MySQL advisory lock and rejects
// ledger versions that are not present in this binary. MySQL DDL can implicitly
// commit, so this function does not claim that a whole migration is transactional.
func Migrate(ctx context.Context, db *sql.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil { return fmt.Errorf("get migration connection: %w", err) }
	defer conn.Close()
	var acquired sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 15)", migrationLockName).Scan(&acquired); err != nil { return fmt.Errorf("acquire migration lock: %w", err) }
	if !acquired.Valid || acquired.Int64 != 1 { return errors.New("could not acquire migration lock within 15 seconds") }
	defer func() { _, _ = conn.ExecContext(context.Background(), "SELECT RELEASE_LOCK(?)", migrationLockName) }()

	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT NOT NULL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	) ENGINE=InnoDB`); err != nil { return fmt.Errorf("create migration ledger: %w", err) }

	migrations, err := loadMigrations()
	if err != nil { return err }
	known := make(map[int64]migration, len(migrations))
	for _, m := range migrations { known[m.version] = m }
	rows, err := conn.QueryContext(ctx, "SELECT version, name FROM schema_migrations ORDER BY version")
	if err != nil { return fmt.Errorf("read migration ledger: %w", err) }
	applied := map[int64]bool{}
	for rows.Next() {
		var version int64
		var name string
		if err := rows.Scan(&version, &name); err != nil { rows.Close(); return err }
		m, ok := known[version]
		if !ok { rows.Close(); return fmt.Errorf("database contains unknown migration version %d; refusing to continue", version) }
		if name != m.name { rows.Close(); return fmt.Errorf("migration %d name mismatch: database=%q binary=%q", version, name, m.name) }
		applied[version] = true
	}
	if err := rows.Err(); err != nil { rows.Close(); return fmt.Errorf("iterate migration ledger: %w", err) }
	if err := rows.Close(); err != nil { return err }

	for _, m := range migrations {
		if applied[m.version] { continue }
		if _, err := conn.ExecContext(ctx, m.up); err != nil { return fmt.Errorf("apply migration %d (%s): %w", m.version, m.name, err) }
		if _, err := conn.ExecContext(ctx, "INSERT INTO schema_migrations(version, name) VALUES (?, ?)", m.version, m.name); err != nil {
			return fmt.Errorf("record migration %d after schema execution: %w; inspect schema before retrying because MySQL DDL may already be committed", m.version, err)
		}
	}
	return nil
}

// RollbackLast is deliberately not part of automatic startup. Use only against
// a disposable database because down migrations may irreversibly drop data.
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
	for i:=1;i<len(out);i++ { if out[i].version != out[i-1].version+1 { return nil, fmt.Errorf("migration version gap: %d followed by %d",out[i-1].version,out[i].version) } }
	return out, nil
}
