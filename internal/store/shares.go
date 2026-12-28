package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"mirage/internal/model"
)

// ShareByToken 按 token 取分享链接，作废的也返回，调用方决定怎么拒绝。
func (s *Store) ShareByToken(ctx context.Context, token string) (model.ShareLink, error) {
	row := s.readDB.QueryRowContext(ctx, "SELECT "+shareColumns+" FROM share_links WHERE token = ?", token)
	return scanShare(row)
}

// CreateShare 插入一条分享链接。
func (s *Store) CreateShare(ctx context.Context, link model.ShareLink) (int64, error) {
	revoked := 0
	if link.Revoked {
		revoked = 1
	}
	res, err := s.writeDB.ExecContext(ctx,
		`INSERT INTO share_links
		 (token, target_type, target_key, password_hash, expires_at, max_visits, visit_count, created_by, created_at, revoked)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		link.Token, link.TargetType, link.TargetKey, link.PasswordHash, link.ExpiresAt, link.MaxVisits,
		link.VisitCount, link.CreatedBy, link.CreatedAt, revoked)
	if err != nil {
		return 0, fmt.Errorf("insert share: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("share id: %w", err)
	}
	return id, nil
}

// ListShares 按创建时间倒序分页。
func (s *Store) ListShares(ctx context.Context, page, perPage int) ([]model.ShareLink, int, error) {
	opts := ListPostsOptions{Page: page, PerPage: perPage}.normalize()
	var total int
	if err := s.readDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM share_links").Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count shares: %w", err)
	}
	rows, err := s.readDB.QueryContext(ctx,
		"SELECT "+shareColumns+" FROM share_links ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?",
		opts.PerPage, (opts.Page-1)*opts.PerPage)
	if err != nil {
		return nil, 0, fmt.Errorf("list shares: %w", err)
	}
	defer rows.Close()
	var links []model.ShareLink
	for rows.Next() {
		link, err := scanShare(rows)
		if err != nil {
			return nil, 0, err
		}
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate shares: %w", err)
	}
	return links, total, nil
}

// CountLiveShares 数还有效的分享链接。过期的不算。
func (s *Store) CountLiveShares(ctx context.Context, now int64) (int, error) {
	var n int
	err := s.readDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM share_links
		 WHERE revoked = 0 AND (expires_at IS NULL OR expires_at > ?)`, now).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count live shares: %w", err)
	}
	return n, nil
}

// RevokeShare 作废一条链接，不删记录。
func (s *Store) RevokeShare(ctx context.Context, id int64) error {
	res, err := s.writeDB.ExecContext(ctx, "UPDATE share_links SET revoked = 1 WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("revoke share: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("revoke share rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// IncrementShareVisits 把通过授权的次数加一。超限时返回 false，不加。
// max_visits 为空表示不限。
func (s *Store) IncrementShareVisits(ctx context.Context, id int64) (bool, error) {
	res, err := s.writeDB.ExecContext(ctx,
		`UPDATE share_links SET visit_count = visit_count + 1
		 WHERE id = ? AND (max_visits IS NULL OR visit_count < max_visits)`, id)
	if err != nil {
		return false, fmt.Errorf("increment share visits: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("increment share visits rows: %w", err)
	}
	return n == 1, nil
}

const shareColumns = `id, token, target_type, target_key, password_hash, expires_at, max_visits,
	visit_count, created_by, created_at, revoked`

func scanShare(sc scanner) (model.ShareLink, error) {
	var link model.ShareLink
	var revoked int
	err := sc.Scan(
		&link.ID, &link.Token, &link.TargetType, &link.TargetKey, &link.PasswordHash,
		&link.ExpiresAt, &link.MaxVisits, &link.VisitCount, &link.CreatedBy, &link.CreatedAt, &revoked,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ShareLink{}, ErrNotFound
		}
		return model.ShareLink{}, fmt.Errorf("scan share: %w", err)
	}
	link.Revoked = revoked != 0
	return link, nil
}
