package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"mirage/internal/model"
)

// ErrConflict 表示唯一键撞了，例如文章 slug 已经被占用。
var ErrConflict = errors.New("store: conflict")

// PostByID 按主键取文章。
func (s *Store) PostByID(ctx context.Context, id int64) (model.Post, error) {
	row := s.readDB.QueryRowContext(ctx, "SELECT "+postColumns+" FROM posts WHERE id = ?", id)
	p, err := scanPost(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Post{}, ErrNotFound
		}
		return model.Post{}, err
	}
	return p, nil
}

// CreatePost 插入一篇文章，返回新 id。slug 已存在返回 ErrConflict。
func (s *Store) CreatePost(ctx context.Context, p model.Post) (int64, error) {
	res, err := s.writeDB.ExecContext(ctx,
		`INSERT INTO posts
		 (slug, title, summary, body_md, section, author_id, tags, cover, status, visibility,
		  reading_minutes, published_at, content_updated_at, created_at, updated_at, sort_order)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Slug, p.Title, p.Summary, p.BodyMD, p.Section, p.AuthorID, p.Tags, p.Cover,
		p.Status, p.Visibility, p.ReadingMinutes, p.PublishedAt, p.ContentUpdatedAt,
		p.CreatedAt, p.UpdatedAt, p.SortOrder)
	if err != nil {
		if isUnique(err) {
			return 0, ErrConflict
		}
		return 0, fmt.Errorf("insert post: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("post id: %w", err)
	}
	return id, nil
}

// UpdatePost 按 id 更新文章。slug 撞上别人的返回 ErrConflict。
func (s *Store) UpdatePost(ctx context.Context, p model.Post) error {
	res, err := s.writeDB.ExecContext(ctx,
		`UPDATE posts SET
		    slug = ?, title = ?, summary = ?, body_md = ?, section = ?, tags = ?, cover = ?,
		    status = ?, visibility = ?, reading_minutes = ?, published_at = ?, updated_at = ?
		 WHERE id = ?`,
		p.Slug, p.Title, p.Summary, p.BodyMD, p.Section, p.Tags, p.Cover,
		p.Status, p.Visibility, p.ReadingMinutes, p.PublishedAt, p.UpdatedAt, p.ID)
	if err != nil {
		if isUnique(err) {
			return ErrConflict
		}
		return fmt.Errorf("update post: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update post rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetPostStatus 只改发布状态，给发布/撤稿快捷入口用。
func (s *Store) SetPostStatus(ctx context.Context, id int64, status string, now int64) error {
	res, err := s.writeDB.ExecContext(ctx,
		"UPDATE posts SET status = ?, updated_at = ? WHERE id = ?",
		status, now, id)
	if err != nil {
		return fmt.Errorf("set post status: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("set post status rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeletePost 删文章，并删掉挂在它上面的附件记录。
func (s *Store) DeletePost(ctx context.Context, id int64) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete post: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		"DELETE FROM attachments WHERE owner_type = 'post' AND owner_key = ?",
		fmt.Sprintf("post:%d", id)); err != nil {
		return fmt.Errorf("delete post attachments: %w", err)
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM posts WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete post: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete post rows: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete post: %w", err)
	}
	return nil
}

// ListPostsByTag 返回带某个标签的一页文章。标签存在 JSON 数组里，个人站的量用 LIKE 就够。
func (s *Store) ListPostsByTag(ctx context.Context, tag, status, visibility string, page, perPage int) ([]model.Post, int, error) {
	opts := ListPostsOptions{Status: status, Visibility: visibility, Page: page, PerPage: perPage}.normalize()
	needle := `"` + tag + `"`
	where := " WHERE tags LIKE ?"
	args := []any{"%" + needle + "%"}
	if status != "" {
		where += " AND status = ?"
		args = append(args, status)
	}
	if visibility != "" {
		where += " AND visibility = ?"
		args = append(args, visibility)
	}

	var total int
	if err := s.readDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM posts"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count posts by tag: %w", err)
	}

	query := "SELECT " + postColumns + " FROM posts" + where +
		" ORDER BY published_at DESC, id DESC LIMIT ? OFFSET ?"
	args = append(args, opts.PerPage, (opts.Page-1)*opts.PerPage)
	rows, err := s.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list posts by tag: %w", err)
	}
	defer rows.Close()

	var posts []model.Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, 0, err
		}
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate posts by tag: %w", err)
	}
	return posts, total, nil
}

// AdminPosts 是后台文章列表。q 按标题模糊搜。
func (s *Store) AdminPosts(ctx context.Context, status, section, q string, page, perPage int) ([]model.Post, int, error) {
	opts := ListPostsOptions{Status: status, Section: section, Page: page, PerPage: perPage}.normalize()
	var conds []string
	var args []any
	if status != "" && status != "all" {
		conds = append(conds, "status = ?")
		args = append(args, status)
	}
	if section != "" {
		conds = append(conds, "section = ?")
		args = append(args, section)
	}
	if q != "" {
		conds = append(conds, "title LIKE ? ESCAPE '\\'")
		args = append(args, "%"+escapeLike(q)+"%")
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.readDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM posts"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count admin posts: %w", err)
	}
	query := "SELECT " + postColumns + " FROM posts" + where +
		" ORDER BY updated_at DESC, id DESC LIMIT ? OFFSET ?"
	args = append(args, opts.PerPage, (opts.Page-1)*opts.PerPage)
	rows, err := s.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list admin posts: %w", err)
	}
	defer rows.Close()
	var posts []model.Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, 0, err
		}
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate admin posts: %w", err)
	}
	return posts, total, nil
}

// RecentPosts 按更新时间取最近的几篇，后台首页用。
func (s *Store) RecentPosts(ctx context.Context, limit int) ([]model.Post, error) {
	if limit <= 0 {
		limit = 5
	}
	rows, err := s.readDB.QueryContext(ctx,
		"SELECT "+postColumns+" FROM posts ORDER BY updated_at DESC, id DESC LIMIT ?", limit)
	if err != nil {
		return nil, fmt.Errorf("recent posts: %w", err)
	}
	defer rows.Close()
	var posts []model.Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recent posts: %w", err)
	}
	return posts, nil
}

// CountPostsByStatus 数某种状态的文章。status 为空则数全部。
func (s *Store) CountPostsByStatus(ctx context.Context, status string) (int, error) {
	query := "SELECT COUNT(*) FROM posts"
	var args []any
	if status != "" {
		query += " WHERE status = ?"
		args = append(args, status)
	}
	var n int
	if err := s.readDB.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count posts by status: %w", err)
	}
	return n, nil
}

// AdjacentPosts 在已发布且公开的序列里取相邻两篇。
// newer 是排序里更靠前的那篇（更新），older 是更靠后的那篇。
// 私密和草稿不参与，否则相邻链接会把它们的存在泄出去。
func (s *Store) AdjacentPosts(ctx context.Context, p model.Post) (newer, older *model.Post, err error) {
	if p.PublishedAt == nil {
		return nil, nil, nil
	}
	pub := *p.PublishedAt
	newer, err = s.onePost(ctx,
		`SELECT `+postColumns+` FROM posts
		 WHERE status = 'published' AND visibility = 'public'
		   AND (published_at > ? OR (published_at = ? AND id > ?))
		 ORDER BY published_at ASC, id ASC LIMIT 1`,
		pub, pub, p.ID)
	if err != nil {
		return nil, nil, err
	}
	older, err = s.onePost(ctx,
		`SELECT `+postColumns+` FROM posts
		 WHERE status = 'published' AND visibility = 'public'
		   AND (published_at < ? OR (published_at = ? AND id < ?))
		 ORDER BY published_at DESC, id DESC LIMIT 1`,
		pub, pub, p.ID)
	if err != nil {
		return nil, nil, err
	}
	return newer, older, nil
}

func (s *Store) onePost(ctx context.Context, query string, args ...any) (*model.Post, error) {
	row := s.readDB.QueryRowContext(ctx, query, args...)
	p, err := scanPost(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}
