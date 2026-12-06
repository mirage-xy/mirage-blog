package store

import (
	"context"
	"fmt"

	"mirage/internal/model"
)

// Session 是一条登录会话。Cookie 里只放 ID，是否有效以这张表为准。
type Session struct {
	ID        string
	UserID    int64
	ExpiresAt int64
}

// CreateSession 写入一条会话。
func (s *Store) CreateSession(ctx context.Context, sess Session, userAgent, ip string, createdAt int64) error {
	_, err := s.writeDB.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, created_at, expires_at, user_agent, ip)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.UserID, createdAt, sess.ExpiresAt, userAgent, ip)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

// SessionUser 按会话 ID 取出还没过期的用户。过期和不存在都是 ErrNotFound。
func (s *Store) SessionUser(ctx context.Context, id string, now int64) (model.User, error) {
	row := s.readDB.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users
		 WHERE id = (SELECT user_id FROM sessions WHERE id = ? AND expires_at > ?)`,
		id, now)
	return scanUser(row)
}

// DeleteSession 删掉一条会话。登出用它。
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.writeDB.ExecContext(ctx, "DELETE FROM sessions WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// DeleteUserSessions 删掉这个用户的全部会话。改密码之后旧 Cookie 必须失效。
func (s *Store) DeleteUserSessions(ctx context.Context, userID int64) error {
	_, err := s.writeDB.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", userID)
	if err != nil {
		return fmt.Errorf("delete user sessions: %w", err)
	}
	return nil
}

// PurgeExpiredSessions 清掉已经过期的会话。
func (s *Store) PurgeExpiredSessions(ctx context.Context, now int64) error {
	_, err := s.writeDB.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", now)
	if err != nil {
		return fmt.Errorf("purge sessions: %w", err)
	}
	return nil
}
