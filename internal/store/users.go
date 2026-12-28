package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"mirage/internal/model"
)

// UserByID 按主键取用户。
func (s *Store) UserByID(ctx context.Context, id int64) (model.User, error) {
	row := s.readDB.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id = ?", id)
	return scanUser(row)
}

// UserByUsername 按用户名取用户。
func (s *Store) UserByUsername(ctx context.Context, username string) (model.User, error) {
	row := s.readDB.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE username = ?", username)
	return scanUser(row)
}

// CreateUser 插入一个用户。用户名已存在返回 ErrConflict。
func (s *Store) CreateUser(ctx context.Context, u model.User) (int64, error) {
	res, err := s.writeDB.ExecContext(ctx,
		`INSERT INTO users
		 (username, display_name, email, password_hash, role, status, created_at, updated_at, last_login_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.Username, u.DisplayName, u.Email, u.PasswordHash, u.Role, u.Status,
		u.CreatedAt, u.UpdatedAt, u.LastLoginAt)
	if err != nil {
		if isUnique(err) {
			return 0, ErrConflict
		}
		return 0, fmt.Errorf("insert user: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("user id: %w", err)
	}
	return id, nil
}

// UpdatePassword 替换密码哈希。
func (s *Store) UpdatePassword(ctx context.Context, userID int64, hash string, now int64) error {
	_, err := s.writeDB.ExecContext(ctx,
		"UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?",
		hash, now, userID)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	return nil
}

// TouchLogin 记下最近一次登录时间。
func (s *Store) TouchLogin(ctx context.Context, userID, now int64) error {
	_, err := s.writeDB.ExecContext(ctx,
		"UPDATE users SET last_login_at = ?, updated_at = ? WHERE id = ?",
		now, now, userID)
	if err != nil {
		return fmt.Errorf("touch login: %w", err)
	}
	return nil
}

const userColumns = `id, username, display_name, email, password_hash, role, status,
	created_at, updated_at, last_login_at`

func scanUser(sc scanner) (model.User, error) {
	var u model.User
	err := sc.Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.PasswordHash, &u.Role, &u.Status,
		&u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, fmt.Errorf("scan user: %w", err)
	}
	return u, nil
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}
