package mysql

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"example.com/user-api/internal/domain"
	"example.com/user-api/internal/service"
	mysqlDriver "github.com/go-sql-driver/mysql"
)

//go:embed 001_init.sql
var migrationFS embed.FS

type UserRepository struct { db *sql.DB }

func NewUserRepository(db *sql.DB) *UserRepository { return &UserRepository{db: db} }

func Migrate(ctx context.Context, db *sql.DB) error {
	schema, err := migrationFS.ReadFile("001_init.sql")
	if err != nil { return fmt.Errorf("read migration: %w", err) }
	if _, err := db.ExecContext(ctx, string(schema)); err != nil { return fmt.Errorf("apply migration: %w", err) }
	return nil
}

func (r *UserRepository) Create(ctx context.Context, user domain.User) (domain.User, error) {
	result, err := r.db.ExecContext(ctx, "INSERT INTO users (name, email) VALUES (?, ?)", user.Name, user.Email)
	if err != nil { return domain.User{}, translateError(err) }
	id, err := result.LastInsertId()
	if err != nil { return domain.User{}, fmt.Errorf("last insert id: %w", err) }
	return r.GetByID(ctx, id)
}

func (r *UserRepository) GetByID(ctx context.Context, id int64) (domain.User, error) {
	var user domain.User
	err := r.db.QueryRowContext(ctx, "SELECT id, name, email, created_at, updated_at FROM users WHERE id = ?", id).
		Scan(&user.ID, &user.Name, &user.Email, &user.CreatedAt, &user.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) { return domain.User{}, service.ErrNotFound }
	if err != nil { return domain.User{}, fmt.Errorf("query user: %w", err) }
	return user, nil
}

func (r *UserRepository) List(ctx context.Context, page, pageSize int) ([]domain.User, int64, error) {
	var total int64
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}
	offset := (page - 1) * pageSize
	rows, err := r.db.QueryContext(ctx, "SELECT id, name, email, created_at, updated_at FROM users ORDER BY id DESC LIMIT ? OFFSET ?", pageSize, offset)
	if err != nil { return nil, 0, fmt.Errorf("list users: %w", err) }
	defer rows.Close()
	users := make([]domain.User, 0)
	for rows.Next() {
		var user domain.User
		if err := rows.Scan(&user.ID, &user.Name, &user.Email, &user.CreatedAt, &user.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil { return nil, 0, fmt.Errorf("iterate users: %w", err) }
	return users, total, nil
}

func (r *UserRepository) Update(ctx context.Context, user domain.User) (domain.User, error) {
	result, err := r.db.ExecContext(ctx, "UPDATE users SET name = ?, email = ? WHERE id = ?", user.Name, user.Email, user.ID)
	if err != nil { return domain.User{}, translateError(err) }
	affected, err := result.RowsAffected()
	if err != nil { return domain.User{}, fmt.Errorf("rows affected: %w", err) }
	if affected == 0 {
		// A no-op update can report zero changed rows even when the row exists.
		return r.GetByID(ctx, user.ID)
	}
	return r.GetByID(ctx, user.ID)
}

func (r *UserRepository) Delete(ctx context.Context, id int64) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", id)
	if err != nil { return fmt.Errorf("delete user: %w", err) }
	affected, err := result.RowsAffected()
	if err != nil { return fmt.Errorf("delete rows affected: %w", err) }
	if affected == 0 { return service.ErrNotFound }
	return nil
}

func translateError(err error) error {
	var mysqlErr *mysqlDriver.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 { return service.ErrEmailExists }
	return err
}
