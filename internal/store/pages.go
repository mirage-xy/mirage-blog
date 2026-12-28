package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"mirage/internal/model"
)

// ListSectionPages 返回一个板块下的子页面，按 sort_order、slug 排。
// visibility 为空表示不过滤。
func (s *Store) ListSectionPages(ctx context.Context, section, visibility string) ([]model.SectionPage, error) {
	query := "SELECT " + pageColumns + " FROM section_pages WHERE section = ?"
	args := []any{section}
	if visibility != "" {
		query += " AND visibility = ?"
		args = append(args, visibility)
	}
	query += " ORDER BY sort_order, slug"

	rows, err := s.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list section pages: %w", err)
	}
	defer rows.Close()

	var pages []model.SectionPage
	for rows.Next() {
		p, err := scanPage(rows)
		if err != nil {
			return nil, err
		}
		pages = append(pages, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate section pages: %w", err)
	}
	return pages, nil
}

// SectionPage 按板块和 slug 取一个子页面。
func (s *Store) SectionPage(ctx context.Context, section, slug string) (model.SectionPage, error) {
	row := s.readDB.QueryRowContext(ctx,
		"SELECT "+pageColumns+" FROM section_pages WHERE section = ? AND slug = ?",
		section, slug)
	return scanPage(row)
}

// UpsertSectionPage 按 (section, slug) 插入或更新子页面。
func (s *Store) UpsertSectionPage(ctx context.Context, p model.SectionPage) error {
	_, err := s.writeDB.ExecContext(ctx,
		`INSERT INTO section_pages
		 (section, slug, title, icon, summary, body_md, visibility, sort_order, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(section, slug) DO UPDATE SET
		    title = excluded.title,
		    icon = excluded.icon,
		    summary = excluded.summary,
		    body_md = excluded.body_md,
		    visibility = excluded.visibility,
		    sort_order = excluded.sort_order,
		    updated_at = excluded.updated_at`,
		p.Section, p.Slug, p.Title, p.Icon, p.Summary, p.BodyMD, p.Visibility, p.SortOrder,
		p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert section page: %w", err)
	}
	return nil
}

const pageColumns = `id, section, slug, title, icon, summary, body_md, visibility, sort_order, created_at, updated_at`

func scanPage(sc scanner) (model.SectionPage, error) {
	var p model.SectionPage
	err := sc.Scan(
		&p.ID, &p.Section, &p.Slug, &p.Title, &p.Icon, &p.Summary, &p.BodyMD,
		&p.Visibility, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.SectionPage{}, ErrNotFound
		}
		return model.SectionPage{}, fmt.Errorf("scan section page: %w", err)
	}
	return p, nil
}
